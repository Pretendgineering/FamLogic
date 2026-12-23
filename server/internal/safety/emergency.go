package safety

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Emergency card limits: short lists the person chooses, never a medical record.
const (
	MaxCardItems   = 20
	MaxCardItem    = 80
	MaxCardNotes   = 500
	MaxCardViewers = 20
	MaxViewsShown  = 50
)

// CardInput is what a person writes on their own card.
type CardInput struct {
	Conditions  []string
	Allergies   []string
	Medications []string
	Notes       string
	LockScreen  bool
	Viewers     []string
}

// View is one read of a card by someone other than its owner.
type View struct {
	ViewerID string
	Viewer   string
	At       string
}

// Card is an emergency card. Viewers and Views are only filled for its owner.
type Card struct {
	MembershipID string
	Name         string
	Mine         bool
	Exists       bool
	Conditions   []string
	Allergies    []string
	Medications  []string
	Notes        string
	LockScreen   bool
	UpdatedAt    string
	Viewers      []Contact
	Views        []View
}

type sealedCard struct {
	Conditions  []string `json:"c"`
	Allergies   []string `json:"a"`
	Medications []string `json:"m"`
	Notes       string   `json:"n"`
}

func cardAAD(group, member string) []byte { return []byte("emergency:" + group + ":" + member) }

func cleanItems(in []string) ([]string, error) {
	out := []string{}
	seen := map[string]bool{}
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v == "" || seen[strings.ToLower(v)] {
			continue
		}
		if utf8.RuneCountInString(v) > MaxCardItem {
			return nil, ErrBad
		}
		seen[strings.ToLower(v)] = true
		out = append(out, v)
	}
	if len(out) > MaxCardItems {
		return nil, ErrBad
	}
	return out, nil
}

// SaveCard writes the actor's own card and the list of people who may read it. Only the person writes
// it, and being an admin or an adult gives no right to read it: the list is the only way in.
func (s *Service) SaveCard(ctx context.Context, a records.Actor, in CardInput) (Card, error) {
	if err := s.can(ctx, a, "interact"); err != nil {
		return Card{}, err
	}
	if s.Seal == nil {
		return Card{}, errors.New("safety: no sealer")
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return Card{}, err
	}
	var c sealedCard
	if c.Conditions, err = cleanItems(in.Conditions); err != nil {
		return Card{}, err
	}
	if c.Allergies, err = cleanItems(in.Allergies); err != nil {
		return Card{}, err
	}
	if c.Medications, err = cleanItems(in.Medications); err != nil {
		return Card{}, err
	}
	c.Notes = strings.TrimSpace(in.Notes)
	if utf8.RuneCountInString(c.Notes) > MaxCardNotes {
		return Card{}, ErrBad
	}
	viewers := map[string]bool{}
	for _, v := range in.Viewers {
		if v == me || v == "" {
			continue
		}
		if _, _, err := s.account(ctx, a.GroupID, v); err != nil {
			return Card{}, ErrBad
		}
		viewers[v] = true
	}
	if len(viewers) > MaxCardViewers {
		return Card{}, ErrBad
	}
	if err := s.Seal.EnsureGroup(ctx, a.GroupID); err != nil {
		return Card{}, err
	}
	raw, _ := json.Marshal(c)
	sealed, err := s.Seal.Seal(ctx, a.GroupID, crypto.ClassSensitive, raw, cardAAD(a.GroupID, me))
	if err != nil {
		return Card{}, err
	}
	lock := 0
	if in.LockScreen {
		lock = 1
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Card{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO safety_emergency_cards (group_id, membership_id, sealed, lock_screen, updated_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (group_id, membership_id) DO UPDATE SET sealed = excluded.sealed, lock_screen = excluded.lock_screen, updated_at = excluded.updated_at`,
		a.GroupID, me, sealed, lock, stamp(s.now())); err != nil {
		return Card{}, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM safety_emergency_viewers WHERE group_id = ? AND owner_id = ?`, a.GroupID, me); err != nil {
		return Card{}, err
	}
	for v := range viewers {
		if _, err := tx.ExecContext(ctx, `INSERT INTO safety_emergency_viewers (group_id, owner_id, viewer_id) VALUES (?, ?, ?)`, a.GroupID, me, v); err != nil {
			return Card{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Card{}, err
	}
	return s.MyCard(ctx, a)
}

func (s *Service) open(ctx context.Context, group, owner string) (Card, error) {
	var blob []byte
	var lock int
	var upd string
	err := s.DB.QueryRowContext(ctx, `SELECT sealed, lock_screen, updated_at FROM safety_emergency_cards WHERE group_id = ? AND membership_id = ?`, group, owner).Scan(&blob, &lock, &upd)
	if errors.Is(err, sql.ErrNoRows) {
		return Card{MembershipID: owner, Conditions: []string{}, Allergies: []string{}, Medications: []string{}}, nil
	}
	if err != nil {
		return Card{}, err
	}
	raw, err := s.Seal.Open(ctx, group, crypto.ClassSensitive, blob, cardAAD(group, owner))
	if err != nil {
		return Card{}, err
	}
	var c sealedCard
	if err := json.Unmarshal(raw, &c); err != nil {
		return Card{}, err
	}
	nz := func(v []string) []string {
		if v == nil {
			return []string{}
		}
		return v
	}
	return Card{MembershipID: owner, Exists: true, Conditions: nz(c.Conditions), Allergies: nz(c.Allergies), Medications: nz(c.Medications), Notes: c.Notes, LockScreen: lock == 1, UpdatedAt: upd}, nil
}

func (s *Service) nameOf(ctx context.Context, group, member string) string {
	var n string
	_ = s.DB.QueryRowContext(ctx, `SELECT display_name FROM memberships WHERE group_id = ? AND id = ?`, group, member).Scan(&n)
	return n
}

// MyCard is the actor's own card with who may read it and who has.
func (s *Service) MyCard(ctx context.Context, a records.Actor) (Card, error) {
	if err := s.can(ctx, a, "interact"); err != nil {
		return Card{}, err
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return Card{}, err
	}
	c, err := s.open(ctx, a.GroupID, me)
	if err != nil {
		return Card{}, err
	}
	c.Mine, c.Name = true, s.nameOf(ctx, a.GroupID, me)
	c.Viewers = []Contact{}
	rows, err := s.DB.QueryContext(ctx, `SELECT v.viewer_id, m.display_name FROM safety_emergency_viewers v JOIN memberships m ON m.id = v.viewer_id
		WHERE v.group_id = ? AND v.owner_id = ? AND m.removed_at IS NULL ORDER BY m.display_name, v.viewer_id`, a.GroupID, me)
	if err != nil {
		return Card{}, err
	}
	for rows.Next() {
		var ct Contact
		if err := rows.Scan(&ct.MembershipID, &ct.Name); err != nil {
			rows.Close()
			return Card{}, err
		}
		c.Viewers = append(c.Viewers, ct)
	}
	rows.Close()
	c.Views = []View{}
	vr, err := s.DB.QueryContext(ctx, `SELECT w.viewer_id, m.display_name, w.at FROM safety_emergency_views w JOIN memberships m ON m.id = w.viewer_id
		WHERE w.group_id = ? AND w.owner_id = ? ORDER BY w.at DESC, w.id DESC LIMIT ?`, a.GroupID, me, MaxViewsShown)
	if err != nil {
		return Card{}, err
	}
	defer vr.Close()
	for vr.Next() {
		var v View
		if err := vr.Scan(&v.ViewerID, &v.Viewer, &v.At); err != nil {
			return Card{}, err
		}
		c.Views = append(c.Views, v)
	}
	return c, vr.Err()
}

// CardOf reads someone else's card. It answers not found unless the owner put the reader on their list,
// so a card cannot be told apart from no card, and each successful read is logged for the owner.
func (s *Service) CardOf(ctx context.Context, a records.Actor, owner string) (Card, error) {
	if err := s.can(ctx, a, "view"); err != nil {
		return Card{}, err
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return Card{}, err
	}
	if owner == me {
		return s.MyCard(ctx, a)
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM safety_emergency_viewers v JOIN safety_emergency_cards c ON c.group_id = v.group_id AND c.membership_id = v.owner_id
		WHERE v.group_id = ? AND v.owner_id = ? AND v.viewer_id = ?`, a.GroupID, owner, me).Scan(&n); err != nil {
		return Card{}, err
	}
	if n == 0 {
		return Card{}, ErrNotFound
	}
	c, err := s.open(ctx, a.GroupID, owner)
	if err != nil {
		return Card{}, err
	}
	c.Name = s.nameOf(ctx, a.GroupID, owner)
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO safety_emergency_views (id, group_id, owner_id, viewer_id, at) VALUES (?, ?, ?, ?, ?)`,
		ids.New("sev", s.now()), a.GroupID, owner, me, stamp(s.now())); err != nil {
		return Card{}, err
	}
	return c, nil
}

// SharedWithMe lists whose cards I may read (names only; opening one is logged).
func (s *Service) SharedWithMe(ctx context.Context, a records.Actor) ([]Contact, error) {
	if err := s.can(ctx, a, "view"); err != nil {
		return nil, err
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT v.owner_id, m.display_name FROM safety_emergency_viewers v
		JOIN safety_emergency_cards c ON c.group_id = v.group_id AND c.membership_id = v.owner_id
		JOIN memberships m ON m.id = v.owner_id AND m.removed_at IS NULL
		WHERE v.group_id = ? AND v.viewer_id = ?`, a.GroupID, me)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Contact{}
	for rows.Next() {
		var c Contact
		if err := rows.Scan(&c.MembershipID, &c.Name); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, rows.Err()
}

// RemoveCard deletes my card, its list and its log of reads.
func (s *Service) RemoveCard(ctx context.Context, a records.Actor) error {
	if err := s.can(ctx, a, "interact"); err != nil {
		return err
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return err
	}
	for _, q := range []string{
		`DELETE FROM safety_emergency_cards WHERE group_id = ? AND membership_id = ?`,
		`DELETE FROM safety_emergency_viewers WHERE group_id = ? AND owner_id = ?`,
		`DELETE FROM safety_emergency_views WHERE group_id = ? AND owner_id = ?`,
	} {
		if _, err := s.DB.ExecContext(ctx, q, a.GroupID, me); err != nil {
			return err
		}
	}
	return nil
}
