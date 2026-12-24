package dietary

import (
	"context"
	"database/sql"
	"strings"
	"unicode/utf8"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Swap is one entry in a group's food swap list: "instead of X, use Y". The list is the group's own
// and starts empty. A swap is only ever a suggestion beside a flagged ingredient: it does not clear
// the conflict, does not say the replacement is safe, and changes no meal until someone records it
// on that one meal.
type Swap struct {
	ID        string `json:"id"`
	InsteadOf string `json:"insteadOf"`
	Use       string `json:"use"`
	Note      string `json:"note"`
	By        string `json:"by"`
}

// SwapNote is shown wherever a swap is offered.
const SwapNote = "From your own swap list. Check the label: a swap does not make a meal safe."

func swapText(s string, max int) (string, bool) {
	s = strings.TrimSpace(s)
	return s, utf8.RuneCountInString(s) <= max && !strings.ContainsAny(s, "\x00\n\r")
}

func (s *Service) swapMember(ctx context.Context, a records.Actor) (string, error) {
	if s.DB == nil {
		return "", ErrNotAllowed
	}
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM memberships WHERE group_id = ? AND account_id = ?`, a.GroupID, a.AccountID).Scan(&id)
	if err != nil {
		return "", ErrNotAllowed
	}
	return id, nil
}

// AddSwap adds one swap to the group's list. It needs the right to change shared dietary
// information, the same right that adds a tag for someone else.
func (s *Service) AddSwap(ctx context.Context, a records.Actor, insteadOf, use, note string) (Swap, error) {
	if !s.may(ctx, a, "edit_shared") {
		return Swap{}, ErrNotAllowed
	}
	i, ok1 := swapText(insteadOf, 80)
	u, ok2 := swapText(use, 80)
	n, ok3 := swapText(note, 200)
	if i == "" || u == "" || !ok1 || !ok2 || !ok3 || strings.EqualFold(i, u) {
		return Swap{}, ErrBad
	}
	by, err := s.swapMember(ctx, a)
	if err != nil {
		return Swap{}, err
	}
	var have int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM dietary_swaps WHERE group_id = ?`, a.GroupID).Scan(&have); err != nil {
		return Swap{}, err
	}
	if have >= 500 {
		return Swap{}, ErrBad
	}
	var dup int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM dietary_swaps WHERE group_id = ? AND lower(instead_of) = lower(?) AND lower(use_this) = lower(?)`, a.GroupID, i, u).Scan(&dup); err != nil {
		return Swap{}, err
	}
	if dup > 0 {
		return Swap{}, ErrBad
	}
	sw := Swap{ID: ids.New("dsw", s.now()), InsteadOf: i, Use: u, Note: n, By: by}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO dietary_swaps (id, group_id, instead_of, use_this, note, by_member, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		sw.ID, a.GroupID, i, u, n, by, s.now().Format("2006-01-02T15:04:05Z07:00"))
	return sw, err
}

// Swaps lists the group's swaps for anyone who may view dietary information.
func (s *Service) Swaps(ctx context.Context, a records.Actor) ([]Swap, error) {
	if !s.may(ctx, a, "view") {
		return nil, ErrNotAllowed
	}
	return s.swaps(ctx, a.GroupID)
}

func (s *Service) swaps(ctx context.Context, group string) ([]Swap, error) {
	out := []Swap{}
	if s.DB == nil {
		return out, nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, instead_of, use_this, note, by_member FROM dietary_swaps WHERE group_id = ? ORDER BY lower(instead_of), lower(use_this)`, group)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var w Swap
		if err := rows.Scan(&w.ID, &w.InsteadOf, &w.Use, &w.Note, &w.By); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// RemoveSwap deletes one swap from the list. Meals that already record it keep what they recorded.
func (s *Service) RemoveSwap(ctx context.Context, a records.Actor, id string) error {
	if !s.may(ctx, a, "edit_shared") {
		return ErrNotAllowed
	}
	if s.DB == nil {
		return ErrNotAllowed
	}
	res, err := s.DB.ExecContext(ctx, `DELETE FROM dietary_swaps WHERE id = ? AND group_id = ?`, id, a.GroupID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// swapsFor returns the swaps whose "instead of" matches an ingredient name, using the same name
// matching as a conflict. The list never changes the result of a check.
func swapsFor(all []Swap, ingredient string) []Swap {
	out := []Swap{}
	for _, w := range all {
		if norm(w.InsteadOf) == norm(ingredient) || strings.Contains(norm(ingredient), norm(w.InsteadOf)) {
			out = append(out, w)
		}
	}
	return out
}
