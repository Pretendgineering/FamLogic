// Package kudos lets a person thank another (S21, spec 06N, IDEA-067). A kudos can be public, in
// which case it also appears in the Family Feed, or private to the giver and the receiver. It may
// carry stars: from an adult who may adjust the rewards ledger they are credited at once; from anyone
// else they are only proposed, and nothing is credited until such an adult approves. Correcting
// credited stars is a linked reversal in the ledger, never an edit of history. Nothing here ranks
// people or counts kudos.
package kudos

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Status of the stars on a kudos.
const (
	StatusNone     = "none"     // no stars attached
	StatusProposed = "proposed" // waiting for an adult who may adjust stars
	StatusCredited = "credited"
	StatusDeclined = "declined"
	StatusReversed = "reversed" // credited, then corrected with a linked reversal
)

// MaxStars is the most one kudos can carry.
const MaxStars = 20

// Errors, safe to show.
var (
	ErrBad        = errors.New("that is not valid")
	ErrNotAllowed = records.ErrNotAllowed
	ErrNotFound   = records.ErrNotFound
)

// Actor is who is acting, in one group.
type Actor = records.Actor

// Authorize reports whether an account may take an action in an area.
type Authorize = records.Authorize

// Stars is the rewards ledger, seen from here: credit stars by hand and correct an entry with a linked
// reversal. Both work as the person asking, so the right to adjust and the audit entry stay with rewards.
type Stars interface {
	Award(ctx context.Context, a Actor, member string, amount int, reason, changeID string) (entryID string, err error)
	Reverse(ctx context.Context, a Actor, entryID, reason string) (reversalID string, err error)
}

// Feed puts a public kudos in the Family Feed as the giver.
type Feed interface {
	CanPost(ctx context.Context, a Actor) (bool, error)
	Post(ctx context.Context, a Actor, text, changeID string) (postID string, err error)
}

// Service keeps kudos.
type Service struct {
	DB    *sql.DB
	Allow Authorize
	Stars Stars
	Feed  Feed
	Now   func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// Kudos is one thank-you as its reader sees it.
type Kudos struct {
	ID        string
	From      string // membership ids
	To        string
	Note      string
	Private   bool
	Stars     int
	Status    string
	CreatedAt time.Time
	// CanDecide says whether the reader may approve, decline or reverse the stars.
	CanDecide bool
}

// Input is a new kudos.
type Input struct {
	To       string
	Note     string
	Private  bool
	Stars    int
	ChangeID string
}

func (s *Service) me(ctx context.Context, a Actor) (string, error) {
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM memberships WHERE group_id = ? AND account_id = ? AND removed_at IS NULL`, a.GroupID, a.AccountID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

func (s *Service) mayAdjust(ctx context.Context, a Actor) bool {
	ok, err := s.Allow(ctx, a.AccountID, a.GroupID, "rewards", "adjust")
	return err == nil && ok
}

func (s *Service) name(ctx context.Context, group, member string) string {
	var n string
	_ = s.DB.QueryRowContext(ctx, `SELECT display_name FROM memberships WHERE id = ? AND group_id = ?`, member, group).Scan(&n)
	return n
}

func clean(t string) string { return strings.TrimSpace(t) }

// Give sends a thank-you. Anyone in the group who may post in the Feed can give one; a private one
// needs nothing more than being in the group. Stars from someone who may adjust the ledger are credited
// at once; from anyone else they wait.
func (s *Service) Give(ctx context.Context, a Actor, in Input) (Kudos, error) {
	me, err := s.me(ctx, a)
	if err != nil {
		return Kudos{}, err
	}
	note := clean(in.Note)
	if note == "" || utf8.RuneCountInString(note) > 500 || strings.ContainsRune(note, 0) {
		return Kudos{}, fmt.Errorf("%w: write a thank-you of up to 500 characters", ErrBad)
	}
	if in.ChangeID == "" {
		return Kudos{}, fmt.Errorf("%w: missing change id", ErrBad)
	}
	if in.Stars < 0 || in.Stars > MaxStars {
		return Kudos{}, fmt.Errorf("%w: stars are 0 to %d", ErrBad, MaxStars)
	}
	if in.To == me {
		return Kudos{}, fmt.Errorf("%w: kudos are for someone else", ErrBad)
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, in.To, a.GroupID).Scan(&n); err != nil || n == 0 {
		return Kudos{}, fmt.Errorf("%w: that person is not in this group", ErrBad)
	}
	// The same change never gives twice.
	var have string
	if err := s.DB.QueryRowContext(ctx, `SELECT id FROM kudos WHERE group_id = ? AND from_member = ? AND change_id = ?`, a.GroupID, me, in.ChangeID).Scan(&have); err == nil {
		return s.get(ctx, a, me, have, false)
	}
	if s.Feed != nil {
		// Anyone permitted to post can thank someone, privately or not.
		ok, err := s.Feed.CanPost(ctx, a)
		if err != nil {
			return Kudos{}, err
		}
		if !ok {
			return Kudos{}, ErrNotAllowed
		}
	}
	id := ids.New("kud", s.now())
	status := StatusNone
	entry := ""
	if in.Stars > 0 {
		status = StatusProposed
		if s.Stars != nil && s.mayAdjust(ctx, a) {
			e, err := s.Stars.Award(ctx, a, in.To, in.Stars, "Kudos: "+note, "kudos-"+id)
			if err != nil {
				return Kudos{}, err
			}
			status, entry = StatusCredited, e
		}
	}
	post := ""
	if !in.Private && s.Feed != nil {
		text := "Thank you, " + s.name(ctx, a.GroupID, in.To) + ": " + note
		p, err := s.Feed.Post(ctx, a, text, "kudos-post-"+id)
		if err != nil {
			return Kudos{}, err
		}
		post = p
	}
	now := s.now().Format(time.RFC3339Nano)
	priv := 0
	if in.Private {
		priv = 1
	}
	decidedBy, decidedAt := "", ""
	if status == StatusCredited {
		decidedBy, decidedAt = me, now
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO kudos (id, group_id, from_member, to_member, note, private, stars, status, post_id, ledger_entry, decided_by, decided_at, change_id, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, id, a.GroupID, me, in.To, note, priv, in.Stars, status, post, entry, decidedBy, decidedAt, in.ChangeID, now); err != nil {
		return Kudos{}, err
	}
	return s.get(ctx, a, me, id, false)
}

const cols = `id, from_member, to_member, note, private, stars, status, created_at`

func scan(r interface{ Scan(...any) error }, canDecide bool) (Kudos, error) {
	var k Kudos
	var priv int
	var at string
	if err := r.Scan(&k.ID, &k.From, &k.To, &k.Note, &priv, &k.Stars, &k.Status, &at); err != nil {
		return Kudos{}, err
	}
	k.Private = priv == 1
	k.CreatedAt, _ = time.Parse(time.RFC3339Nano, at)
	k.CanDecide = canDecide
	return k, nil
}

// get reads one kudos. A private one is for its two people only; a decider (someone who may adjust
// stars) also reads it, but without the note.
func (s *Service) get(ctx context.Context, a Actor, me, id string, decider bool) (Kudos, error) {
	k, err := scan(s.DB.QueryRowContext(ctx, `SELECT `+cols+` FROM kudos WHERE id = ? AND group_id = ?`, id, a.GroupID), s.mayAdjust(ctx, a))
	if errors.Is(err, sql.ErrNoRows) {
		return Kudos{}, ErrNotFound
	}
	if err == nil && k.Private && k.From != me && k.To != me {
		if !decider {
			return Kudos{}, ErrNotFound
		}
		k.Note = ""
	}
	return k, err
}

// Mine lists the kudos I gave or received, newest first. A private one is for its two people only.
func (s *Service) Mine(ctx context.Context, a Actor, limit int) ([]Kudos, error) {
	me, err := s.me(ctx, a)
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	adjust := s.mayAdjust(ctx, a)
	rows, err := s.DB.QueryContext(ctx, `SELECT `+cols+` FROM kudos WHERE group_id = ? AND (from_member = ? OR to_member = ?) ORDER BY created_at DESC, id DESC LIMIT ?`, a.GroupID, me, me, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Kudos{}
	for rows.Next() {
		k, err := scan(rows, adjust)
		if err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// Waiting lists kudos whose stars wait for an adult who may adjust the ledger. Only such an adult sees
// the list; everyone else gets an empty one. A private kudos shows only its note-free outline: who, how
// many stars, never the note.
func (s *Service) Waiting(ctx context.Context, a Actor) ([]Kudos, error) {
	if _, err := s.me(ctx, a); err != nil {
		return nil, err
	}
	out := []Kudos{}
	if !s.mayAdjust(ctx, a) {
		return out, nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+cols+` FROM kudos WHERE group_id = ? AND status = ? ORDER BY created_at, id`, a.GroupID, StatusProposed)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		k, err := scan(rows, true)
		if err != nil {
			return nil, err
		}
		if k.Private {
			k.Note = ""
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

func (s *Service) load(ctx context.Context, a Actor, id string) (k Kudos, entry string, err error) {
	row := s.DB.QueryRowContext(ctx, `SELECT `+cols+`, ledger_entry FROM kudos WHERE id = ? AND group_id = ?`, id, a.GroupID)
	var priv int
	var at string
	if err := row.Scan(&k.ID, &k.From, &k.To, &k.Note, &priv, &k.Stars, &k.Status, &at, &entry); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Kudos{}, "", ErrNotFound
		}
		return Kudos{}, "", err
	}
	k.Private = priv == 1
	k.CreatedAt, _ = time.Parse(time.RFC3339Nano, at)
	return k, entry, nil
}

// Approve credits the proposed stars. It needs the right to adjust the ledger.
func (s *Service) Approve(ctx context.Context, a Actor, id string) (Kudos, error) {
	me, err := s.me(ctx, a)
	if err != nil {
		return Kudos{}, err
	}
	if !s.mayAdjust(ctx, a) || s.Stars == nil {
		return Kudos{}, ErrNotAllowed
	}
	k, _, err := s.load(ctx, a, id)
	if err != nil {
		return Kudos{}, err
	}
	if k.Status != StatusProposed {
		return Kudos{}, fmt.Errorf("%w: these stars are not waiting", ErrBad)
	}
	e, err := s.Stars.Award(ctx, a, k.To, k.Stars, "Kudos: "+k.Note, "kudos-"+id)
	if err != nil {
		return Kudos{}, err
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE kudos SET status = ?, ledger_entry = ?, decided_by = ?, decided_at = ? WHERE id = ? AND status = ?`, StatusCredited, e, me, s.now().Format(time.RFC3339Nano), id, StatusProposed)
	if err != nil {
		return Kudos{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Kudos{}, fmt.Errorf("%w: these stars were already decided", ErrBad)
	}
	return s.get(ctx, a, me, id, true)
}

// Decline leaves the proposed stars uncredited. The thank-you itself stays.
func (s *Service) Decline(ctx context.Context, a Actor, id string) (Kudos, error) {
	me, err := s.me(ctx, a)
	if err != nil {
		return Kudos{}, err
	}
	if !s.mayAdjust(ctx, a) {
		return Kudos{}, ErrNotAllowed
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE kudos SET status = ?, decided_by = ?, decided_at = ? WHERE id = ? AND group_id = ? AND status = ?`, StatusDeclined, me, s.now().Format(time.RFC3339Nano), id, a.GroupID, StatusProposed)
	if err != nil {
		return Kudos{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Kudos{}, fmt.Errorf("%w: these stars are not waiting", ErrBad)
	}
	return s.get(ctx, a, me, id, true)
}

// Reverse corrects credited stars with a linked reversal in the rewards ledger. History is never edited.
func (s *Service) Reverse(ctx context.Context, a Actor, id, reason string) (Kudos, error) {
	me, err := s.me(ctx, a)
	if err != nil {
		return Kudos{}, err
	}
	if !s.mayAdjust(ctx, a) || s.Stars == nil {
		return Kudos{}, ErrNotAllowed
	}
	k, entry, err := s.load(ctx, a, id)
	if err != nil {
		return Kudos{}, err
	}
	if k.Status != StatusCredited || entry == "" {
		return Kudos{}, fmt.Errorf("%w: only credited stars can be reversed", ErrBad)
	}
	rev, err := s.Stars.Reverse(ctx, a, entry, "Kudos correction: "+clean(reason))
	if err != nil {
		return Kudos{}, err
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE kudos SET status = ?, reversal_entry = ?, decided_by = ?, decided_at = ? WHERE id = ? AND status = ?`, StatusReversed, rev, me, s.now().Format(time.RFC3339Nano), id, StatusCredited); err != nil {
		return Kudos{}, err
	}
	return s.get(ctx, a, me, id, true)
}
