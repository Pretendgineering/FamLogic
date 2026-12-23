// Package records is the record store: the common envelope, sealed private
// and sensitive payloads, revisions, and safe handling of stale and repeated
// saves (spec 12.5, DATA-01, DATA-02). Modules store their data here.
package records

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/journal"
	"github.com/pretendgineering/famlogic/server/internal/policy"
)

// Classes decide how a payload is stored (02E, 02F).
const (
	ClassShared    = "shared-ordinary"
	ClassPrivate   = "private"
	ClassSensitive = "sensitive"
)

// Errors.
var (
	ErrNotFound   = errors.New("not found")
	ErrNotAllowed = errors.New("you cannot do that here")
	ErrReserved   = errors.New("that field belongs to the system and cannot be set")
	ErrBadInput   = errors.New("bad record")
)

// ConflictError is returned by UpdateStrict when someone changed the same
// field since the caller's revision. Nothing was written, so the caller can
// tell the person which change was not made and why.
type ConflictError struct{ Fields []string }

func (e *ConflictError) Error() string {
	return "someone changed this since your version, so your change was not made: " + strings.Join(e.Fields, ", ")
}

// reserved envelope names that a payload patch may never carry: ownership
// cannot be forged by editing (DATA-01).
var reserved = map[string]bool{"id": true, "group_id": true, "family": true, "schema": true, "owner_id": true, "created_by": true,
	"created_at": true, "updated_at": true, "revision": true, "class": true, "audience": true, "deleted_at": true}

// Sealer encrypts payloads under the key hierarchy.
type Sealer interface {
	EnsureGroup(ctx context.Context, group string) error
	Seal(ctx context.Context, group, class string, plaintext, aad []byte) ([]byte, error)
	Open(ctx context.Context, group, class string, sealed, aad []byte) ([]byte, error)
}

// Authorize is policy.Decide for an account in a group.
type Authorize func(ctx context.Context, accountID, groupID, area, action string) (bool, error)

// Service stores records.
type Service struct {
	DB    *sql.DB
	Seal  Sealer
	Allow Authorize
	Now   func() time.Time
}

// Actor is who is acting, in one group.
type Actor struct{ AccountID, GroupID string }

type viaKey struct{}

// WithVia marks a request as made through an agent credential (named by via), so what it writes can say
// so. The person is still the actor; this only labels the way in.
func WithVia(ctx context.Context, via string) context.Context {
	return context.WithValue(ctx, viaKey{}, via)
}

// Via is the label set by WithVia, or empty for a person acting directly.
func Via(ctx context.Context) string { v, _ := ctx.Value(viaKey{}).(string); return v }

// Record is a record as its reader sees it.
type Record struct {
	ID, GroupID, Family, OwnerID, CreatedBy, Class string
	Schema, Revision                               int
	Audience                                       policy.Audience
	Payload                                        map[string]any
	CreatedAt, UpdatedAt                           time.Time
	Deleted                                        bool
}

// Conflict is a preserved losing edit.
type Conflict struct {
	ID, RecordID, Field string
	Kept, Rejected      any
}

// Result is what a save returns.
type Result struct {
	Record    Record
	Merged    bool       // a stale save was merged with newer changes
	Conflicts []Conflict // fields where the stale save lost and was preserved
	Replayed  bool       // this change id had already been applied
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

type member struct {
	id    string
	admin bool
}

func (s *Service) member(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, a Actor) (member, error) {
	var m member
	err := q.QueryRowContext(ctx, `SELECT id, is_group_admin FROM memberships
		WHERE group_id = ? AND account_id = ? AND removed_at IS NULL
		  AND NOT (suspended_at IS NOT NULL AND (suspended_until IS NULL OR suspended_until > ?))`,
		a.GroupID, a.AccountID, stamp(s.now())).Scan(&m.id, &m.admin)
	if errors.Is(err, sql.ErrNoRows) {
		return m, ErrNotFound
	}
	return m, err
}

// MembershipOf returns the actor's membership id in the group, for modules
// that need to name the person acting (for example to follow a container's
// audience). It fails with ErrNotFound for someone who is not an active member.
func (s *Service) MembershipOf(ctx context.Context, a Actor) (string, error) {
	m, err := s.member(ctx, s.DB, a)
	return m.id, err
}

// Allowed reports whether the actor's group permissions let them take an
// action in a family (such as create_personal), before anything is stored.
func (s *Service) Allowed(ctx context.Context, a Actor, family, action string) (bool, error) {
	return s.allowed(ctx, a, family, action)
}

func (s *Service) allowed(ctx context.Context, a Actor, area, action string) (bool, error) {
	if s.Allow == nil {
		return false, nil
	}
	return s.Allow(ctx, a.AccountID, a.GroupID, area, action)
}

func (s *Service) encode(ctx context.Context, group, class, id string, rev int, payload map[string]any) ([]byte, error) {
	b, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	if class == ClassShared {
		return b, nil
	}
	return s.Seal.Seal(ctx, group, class, b, []byte(id+":"+strconv.Itoa(rev)))
}

func (s *Service) decode(ctx context.Context, group, class, id string, rev int, blob []byte) (map[string]any, error) {
	b := blob
	if class != ClassShared {
		var err error
		if b, err = s.Seal.Open(ctx, group, class, blob, []byte(id+":"+strconv.Itoa(rev))); err != nil {
			return nil, err
		}
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = map[string]any{}
	}
	return out, nil
}

func checkPayload(p map[string]any) error {
	for k := range p {
		if reserved[k] {
			return fmt.Errorf("%w: %s", ErrReserved, k)
		}
	}
	return nil
}

type row struct {
	id, group, family, owner, createdBy, class, audience string
	schema, rev                                          int
	created, updated                                     string
	payload                                              []byte
	deleted                                              sql.NullString
}

func (s *Service) loadRow(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, id string) (row, error) {
	var r row
	err := q.QueryRowContext(ctx, `SELECT id, group_id, family, schema, owner_id, created_by, created_at, updated_at, revision, class, audience, payload, deleted_at
		FROM records WHERE id = ?`, id).Scan(&r.id, &r.group, &r.family, &r.schema, &r.owner, &r.createdBy, &r.created, &r.updated, &r.rev, &r.class, &r.audience, &r.payload, &r.deleted)
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrNotFound
	}
	return r, err
}

// eligible lists the memberships that can currently be audience members.
func (s *Service) eligible(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, group string) ([]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT id FROM memberships WHERE group_id = ? AND removed_at IS NULL
		AND NOT (suspended_at IS NOT NULL AND (suspended_until IS NULL OR suspended_until > ?))`, group, stamp(s.now()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// canRead decides whether a member may see a record: private records are the
// owner's alone, whatever anyone's role; others need the audience to include
// them (03C).
func (s *Service) canRead(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, m member, r row) (bool, error) {
	if r.class == ClassPrivate || r.audience == "" {
		return r.owner == m.id, nil
	}
	var aud policy.Audience
	if err := json.Unmarshal([]byte(r.audience), &aud); err != nil {
		return false, err
	}
	if r.owner == m.id {
		return true, nil
	}
	el, err := s.eligible(ctx, q, r.group)
	if err != nil {
		return false, err
	}
	for _, id := range aud.Resolve(r.owner, el) {
		if id == m.id {
			return true, nil
		}
	}
	return false, nil
}

func (s *Service) toRecord(ctx context.Context, r row) (Record, error) {
	p, err := s.decode(ctx, r.group, r.class, r.id, r.rev, r.payload)
	if err != nil {
		return Record{}, err
	}
	var aud policy.Audience
	_ = json.Unmarshal([]byte(r.audience), &aud)
	c, _ := time.Parse(time.RFC3339Nano, r.created)
	u, _ := time.Parse(time.RFC3339Nano, r.updated)
	return Record{ID: r.id, GroupID: r.group, Family: r.family, OwnerID: r.owner, CreatedBy: r.createdBy, Class: r.class, Schema: r.schema,
		Revision: r.rev, Audience: aud, Payload: p, CreatedAt: c, UpdatedAt: u, Deleted: r.deleted.Valid}, nil
}

// Get returns a record the actor may read. A record they may not read is
// reported as missing.
func (s *Service) Get(ctx context.Context, a Actor, id string) (Record, error) {
	m, err := s.member(ctx, s.DB, a)
	if err != nil {
		return Record{}, ErrNotFound
	}
	r, err := s.loadRow(ctx, s.DB, id)
	if err != nil || r.group != a.GroupID || r.deleted.Valid {
		return Record{}, ErrNotFound
	}
	if ok, err := s.canRead(ctx, s.DB, m, r); err != nil || !ok {
		if err != nil {
			return Record{}, err
		}
		return Record{}, ErrNotFound
	}
	if ok, err := s.allowed(ctx, a, r.family, "view"); err != nil || (!ok && r.owner != m.id) {
		if err != nil {
			return Record{}, err
		}
		return Record{}, ErrNotFound
	}
	return s.toRecord(ctx, r)
}

// CreateInput describes a new record.
type CreateInput struct {
	Family   string
	Schema   int
	Class    string
	Audience policy.Audience
	Payload  map[string]any
	ChangeID string
}

// Create stores a new record. The creator owns it. A private record goes to
// the creator's personal space; anything else needs a shared destination.
func (s *Service) Create(ctx context.Context, a Actor, in CreateInput) (Result, error) {
	return s.create(ctx, a, in, "")
}

// CreateGranted is Create for a record that a narrower grant than creating in a
// shared place allows, such as a person writing their own profile card. The
// caller names the action to check; "-" skips the check for callers that made
// it already.
func (s *Service) CreateGranted(ctx context.Context, a Actor, in CreateInput, grant string) (Result, error) {
	if grant == "" {
		return Result{}, ErrBadInput
	}
	return s.create(ctx, a, in, grant)
}

func (s *Service) create(ctx context.Context, a Actor, in CreateInput, grant string) (Result, error) {
	if in.Family == "" || in.ChangeID == "" || (in.Class != ClassShared && in.Class != ClassPrivate && in.Class != ClassSensitive) {
		return Result{}, ErrBadInput
	}
	if err := checkPayload(in.Payload); err != nil {
		return Result{}, err
	}
	if in.Class == ClassPrivate {
		in.Audience = policy.Audience{Kind: policy.AudiencePrivate}
	}
	action := "create_shared"
	if in.Class == ClassPrivate || in.Audience.Kind == policy.AudiencePrivate {
		action = "create_personal"
	}
	if grant != "" {
		action = grant
	}
	if action != "-" {
		if ok, err := s.allowed(ctx, a, in.Family, action); err != nil || !ok {
			if err != nil {
				return Result{}, err
			}
			return Result{}, ErrNotAllowed
		}
	}
	now := s.now()
	var out Result
	err := s.write(ctx, a.GroupID, func(tx *sql.Tx) error {
		m, err := s.member(ctx, tx, a)
		if err != nil {
			return ErrNotAllowed
		}
		if rep, ok, err := s.replay(ctx, tx, in.ChangeID); err != nil {
			return err
		} else if ok {
			r, err := s.loadRow(ctx, tx, rep)
			if err != nil {
				return err
			}
			rec, err := s.toRecord(ctx, r)
			out = Result{Record: rec, Replayed: true}
			return err
		}
		if in.Class != ClassPrivate {
			el, err := s.eligible(ctx, tx, a.GroupID)
			if err != nil {
				return err
			}
			known := map[string]bool{}
			for _, id := range el {
				known[id] = true
			}
			if err := in.Audience.Validate(known); err != nil {
				return err
			}
		}
		id := ids.New(prefix(in.Family), now)
		aud, _ := json.Marshal(in.Audience)
		if in.Payload == nil {
			in.Payload = map[string]any{}
		}
		blob, err := s.encode(ctx, a.GroupID, in.Class, id, 1, in.Payload)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO records (id, group_id, family, schema, owner_id, created_by, created_at, updated_at, revision, class, audience, payload)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?)`, id, a.GroupID, in.Family, max(in.Schema, 1), m.id, m.id, stamp(now), stamp(now), in.Class, string(aud), blob); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO record_revisions (record_id, revision, payload, changed_by, changed_at) VALUES (?, 1, ?, ?, ?)`, id, blob, m.id, stamp(now)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO record_changes (change_id, record_id, revision, at) VALUES (?, ?, 1, ?)`, in.ChangeID, id, stamp(now)); err != nil {
			return err
		}
		if _, err := journal.Append(ctx, tx, a.GroupID, in.Family+".created", id, now); err != nil {
			return err
		}
		r, err := s.loadRow(ctx, tx, id)
		if err != nil {
			return err
		}
		rec, err := s.toRecord(ctx, r)
		out = Result{Record: rec}
		return err
	})
	return out, err
}

func prefix(family string) string {
	if len(family) > 4 {
		family = family[:4]
	}
	return family
}

// write runs fn in a transaction that starts with a write to the group, so
// competing saves take turns and each sees the other's result.
func (s *Service) write(ctx context.Context, group string, fn func(tx *sql.Tx) error) error {
	// The group's keys are made before the transaction, which would otherwise
	// hold the database while they are written.
	if s.Seal != nil {
		if err := s.Seal.EnsureGroup(ctx, group); err != nil {
			return err
		}
		for _, class := range []string{ClassPrivate, ClassSensitive} {
			if _, err := s.Seal.Seal(ctx, group, class, []byte("{}"), []byte("warm")); err != nil {
				return err
			}
		}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE groups SET id = id WHERE id = ?`, group); err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) replay(ctx context.Context, tx *sql.Tx, changeID string) (string, bool, error) {
	var rec string
	err := tx.QueryRowContext(ctx, `SELECT record_id FROM record_changes WHERE change_id = ?`, changeID).Scan(&rec)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return rec, err == nil, err
}

func sortedKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Update applies a patch (changed fields only) made against baseRevision.
// If others saved since, fields they did not touch merge in; fields both sides
// changed to different values keep the newer value and the stale save's value
// is preserved as a conflict for review (DATA-01).
func (s *Service) Update(ctx context.Context, a Actor, id string, baseRevision int, patch map[string]any, changeID string) (Result, error) {
	return s.update(ctx, a, id, baseRevision, patch, changeID, "", false)
}

// UpdateStrict is UpdateGranted for an explicit person-made change that must
// never be lost silently (ticking or unticking something offline): if any
// field in the patch was changed by someone else since baseRevision to a
// different value, nothing is written and a *ConflictError names the fields.
func (s *Service) UpdateStrict(ctx context.Context, a Actor, id string, baseRevision int, patch map[string]any, changeID, action string) (Result, error) {
	if action == "" {
		return Result{}, ErrBadInput
	}
	return s.update(ctx, a, id, baseRevision, patch, changeID, action, true)
}

// UpdateGranted is Update for a change that a narrower grant than editing
// allows, such as completing an assigned task. The caller names the action and
// must limit the patch to what that action may change; the grant is checked
// here and an edit grant is not required.
func (s *Service) UpdateGranted(ctx context.Context, a Actor, id string, baseRevision int, patch map[string]any, changeID, action string) (Result, error) {
	if action == "" {
		return Result{}, ErrBadInput
	}
	return s.update(ctx, a, id, baseRevision, patch, changeID, action, false)
}

// update is Update. A grant names the action to check instead of the edit
// grant: a restore checks its own grant (02N) and a completion checks complete.
// The special value "-" skips the check for callers that already made it.
func (s *Service) update(ctx context.Context, a Actor, id string, baseRevision int, patch map[string]any, changeID string, grant string, strict bool) (Result, error) {
	if changeID == "" || baseRevision < 1 {
		return Result{}, ErrBadInput
	}
	if err := checkPayload(patch); err != nil {
		return Result{}, err
	}
	now := s.now()
	var out Result
	err := s.write(ctx, a.GroupID, func(tx *sql.Tx) error {
		m, err := s.member(ctx, tx, a)
		if err != nil {
			return ErrNotFound
		}
		r, err := s.loadRow(ctx, tx, id)
		if err != nil || r.group != a.GroupID || r.deleted.Valid {
			return ErrNotFound
		}
		if ok, err := s.canRead(ctx, tx, m, r); err != nil || !ok {
			if err != nil {
				return err
			}
			return ErrNotFound
		}
		action := "edit_shared"
		if r.owner == m.id {
			action = "edit_own"
		}
		if grant != "" {
			action = grant
		}
		if grant != "-" {
			if ok, err := s.allowed(ctx, a, r.family, action); err != nil || !ok {
				if err != nil {
					return err
				}
				return ErrNotAllowed
			}
		}
		if _, ok, err := s.replay(ctx, tx, changeID); err != nil {
			return err
		} else if ok {
			rec, err := s.toRecord(ctx, r)
			out = Result{Record: rec, Replayed: true}
			return err
		}
		if baseRevision > r.rev {
			return ErrBadInput
		}
		current, err := s.decode(ctx, r.group, r.class, r.id, r.rev, r.payload)
		if err != nil {
			return err
		}
		next := map[string]any{}
		for k, v := range current {
			next[k] = v
		}
		var conflicts []Conflict
		if baseRevision == r.rev {
			for k, v := range patch {
				next[k] = v
			}
		} else {
			base, err := s.payloadAt(ctx, tx, r, baseRevision)
			if err != nil {
				return err
			}
			for _, k := range sortedKeys(patch) {
				v := patch[k]
				changedSince := !reflect.DeepEqual(base[k], current[k])
				if changedSince && !reflect.DeepEqual(current[k], v) {
					conflicts = append(conflicts, Conflict{Field: k, Kept: current[k], Rejected: v})
					continue
				}
				next[k] = v
			}
		}
		if strict && len(conflicts) > 0 {
			fields := make([]string, 0, len(conflicts))
			for _, c := range conflicts {
				fields = append(fields, c.Field)
			}
			return &ConflictError{Fields: fields}
		}
		rev := r.rev + 1
		blob, err := s.encode(ctx, r.group, r.class, r.id, rev, next)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE records SET payload = ?, revision = ?, updated_at = ? WHERE id = ?`, blob, rev, stamp(now), r.id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO record_revisions (record_id, revision, payload, changed_by, changed_at) VALUES (?, ?, ?, ?, ?)`, r.id, rev, blob, m.id, stamp(now)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO record_changes (change_id, record_id, revision, at) VALUES (?, ?, ?, ?)`, changeID, r.id, rev, stamp(now)); err != nil {
			return err
		}
		for i := range conflicts {
			conflicts[i].ID, conflicts[i].RecordID = ids.New("cfl", now), r.id
			kept, _ := json.Marshal(conflicts[i].Kept)
			rej, _ := json.Marshal(conflicts[i].Rejected)
			// Conflicting values can be private: seal them like the payload.
			if r.class != ClassShared {
				if kept, err = s.Seal.Seal(ctx, r.group, r.class, kept, []byte(conflicts[i].ID+":k")); err != nil {
					return err
				}
				if rej, err = s.Seal.Seal(ctx, r.group, r.class, rej, []byte(conflicts[i].ID+":r")); err != nil {
					return err
				}
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO record_conflicts (id, record_id, field, base_revision, kept, rejected, rejected_by, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
				conflicts[i].ID, r.id, conflicts[i].Field, baseRevision, kept, rej, m.id, stamp(now)); err != nil {
				return err
			}
		}
		if _, err := journal.Append(ctx, tx, r.group, r.family+".updated", r.id, now); err != nil {
			return err
		}
		nr, err := s.loadRow(ctx, tx, r.id)
		if err != nil {
			return err
		}
		rec, err := s.toRecord(ctx, nr)
		out = Result{Record: rec, Merged: baseRevision < r.rev, Conflicts: conflicts}
		return err
	})
	return out, err
}

func (s *Service) payloadAt(ctx context.Context, tx *sql.Tx, r row, rev int) (map[string]any, error) {
	var blob []byte
	err := tx.QueryRowContext(ctx, `SELECT payload FROM record_revisions WHERE record_id = ? AND revision = ?`, r.id, rev).Scan(&blob)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrBadInput // that version has been purged: re-read and retry
	}
	if err != nil {
		return nil, err
	}
	return s.decode(ctx, r.group, r.class, r.id, rev, blob)
}

// Conflicts lists unresolved conflicts on a record for someone allowed to
// review it: its owner, or a Group Admin for a shared record they can read.
func (s *Service) Conflicts(ctx context.Context, a Actor, id string) ([]Conflict, error) {
	m, err := s.member(ctx, s.DB, a)
	if err != nil {
		return nil, ErrNotFound
	}
	r, err := s.loadRow(ctx, s.DB, id)
	if err != nil || r.group != a.GroupID {
		return nil, ErrNotFound
	}
	if ok, err := s.canRead(ctx, s.DB, m, r); err != nil || !ok {
		if err != nil {
			return nil, err
		}
		return nil, ErrNotFound
	}
	if r.owner != m.id && !(m.admin && r.class == ClassShared) {
		return nil, ErrNotFound
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, field, kept, rejected FROM record_conflicts WHERE record_id = ? AND resolved_at IS NULL ORDER BY created_at, id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Conflict
	for rows.Next() {
		c := Conflict{RecordID: id}
		var kept, rej []byte
		if err := rows.Scan(&c.ID, &c.Field, &kept, &rej); err != nil {
			return nil, err
		}
		if r.class != ClassShared {
			if kept, err = s.Seal.Open(ctx, r.group, r.class, kept, []byte(c.ID+":k")); err != nil {
				return nil, err
			}
			if rej, err = s.Seal.Open(ctx, r.group, r.class, rej, []byte(c.ID+":r")); err != nil {
				return nil, err
			}
		}
		_ = json.Unmarshal(kept, &c.Kept)
		_ = json.Unmarshal(rej, &c.Rejected)
		out = append(out, c)
	}
	return out, rows.Err()
}

// ResolveConflict closes a conflict. useRejected puts the preserved value
// back as a new revision; otherwise the kept value stands. Either way the
// conflict is marked resolved.
func (s *Service) ResolveConflict(ctx context.Context, a Actor, conflictID string, useRejected bool) error {
	var recID string
	if err := s.DB.QueryRowContext(ctx, `SELECT record_id FROM record_conflicts WHERE id = ? AND resolved_at IS NULL`, conflictID).Scan(&recID); err != nil {
		return ErrNotFound
	}
	open, err := s.Conflicts(ctx, a, recID)
	if err != nil {
		return err
	}
	var c *Conflict
	for i := range open {
		if open[i].ID == conflictID {
			c = &open[i]
		}
	}
	if c == nil {
		return ErrNotFound
	}
	now := s.now()
	if useRejected {
		cur, err := s.Get(ctx, a, recID)
		if err != nil {
			return err
		}
		if _, err := s.Update(ctx, a, recID, cur.Revision, map[string]any{c.Field: c.Rejected}, "resolve-"+conflictID); err != nil {
			return err
		}
	}
	m, err := s.member(ctx, s.DB, a)
	if err != nil {
		return ErrNotFound
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE record_conflicts SET resolved_at = ?, resolved_by = ? WHERE id = ? AND resolved_at IS NULL`, stamp(now), m.id, conflictID)
	return err
}

// List returns the live records of one family that the actor may read, newest
// first. A record they may not read is left out, never reported.
func (s *Service) List(ctx context.Context, a Actor, family string) ([]Record, error) {
	m, err := s.member(ctx, s.DB, a)
	if err != nil {
		return nil, ErrNotFound
	}
	viewAll, err := s.allowed(ctx, a, family, "view")
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM records WHERE group_id = ? AND family = ? AND deleted_at IS NULL ORDER BY created_at DESC, id DESC`, a.GroupID, family)
	if err != nil {
		return nil, err
	}
	var idList []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		idList = append(idList, id)
	}
	rows.Close()
	var out []Record
	for _, id := range idList {
		r, err := s.loadRow(ctx, s.DB, id)
		if err != nil {
			return nil, err
		}
		if ok, err := s.canRead(ctx, s.DB, m, r); err != nil {
			return nil, err
		} else if !ok || (!viewAll && r.owner != m.id) {
			continue
		}
		rec, err := s.toRecord(ctx, r)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, nil
}

// GetUnfiltered returns one live record of a group, whoever may read it. It is
// for the server's own follow-up work, such as passing a host's current
// audience to the polls on it. Never return it to a client without checking
// that client may read it.
func (s *Service) GetUnfiltered(ctx context.Context, group, id string) (Record, error) {
	r, err := s.loadRow(ctx, s.DB, id)
	if err != nil || r.group != group || r.deleted.Valid {
		return Record{}, ErrNotFound
	}
	return s.toRecord(ctx, r)
}

// ListUnfiltered returns every live record of a family in a group, whoever may
// read it. It exists for the server's own integrity checks, such as finding a
// dependency loop that passes through work one person cannot see. Never return
// its results to a client without filtering them for that client.
func (s *Service) ListUnfiltered(ctx context.Context, group, family string) ([]Record, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM records WHERE group_id = ? AND family = ? AND deleted_at IS NULL`, group, family)
	if err != nil {
		return nil, err
	}
	var idList []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		idList = append(idList, id)
	}
	rows.Close()
	var out []Record
	for _, id := range idList {
		r, err := s.loadRow(ctx, s.DB, id)
		if err != nil {
			return nil, err
		}
		rec, err := s.toRecord(ctx, r)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, nil
}
