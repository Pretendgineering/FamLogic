package calendar

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
)

func (s *Service) membership(ctx context.Context, a Actor) (string, error) {
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM memberships WHERE group_id = ? AND account_id = ? AND removed_at IS NULL`, a.GroupID, a.AccountID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

// HiddenLayers returns the calendars this member has switched off, still
// readable by them. A calendar they can no longer read is not listed.
func (s *Service) HiddenLayers(ctx context.Context, a Actor) ([]string, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT calendar_id FROM calendar_layers_hidden WHERE membership_id = ?`, me)
	if err != nil {
		return nil, err
	}
	var stored []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		stored = append(stored, id)
	}
	rows.Close()
	readable, err := s.ListCalendars(ctx, a)
	if err != nil {
		return nil, err
	}
	ok := map[string]bool{BirthdaysLayer: true, DaysLayer: true}
	for _, c := range readable {
		ok[c.ID] = true
	}
	out := []string{}
	for _, id := range stored {
		if ok[id] {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out, nil
}

// SetHiddenLayers replaces the set of calendars this member has switched off.
// It names only calendars they can read, and changes no one's access.
func (s *Service) SetHiddenLayers(ctx context.Context, a Actor, hidden []string) error {
	me, err := s.membership(ctx, a)
	if err != nil {
		return err
	}
	readable, err := s.ListCalendars(ctx, a)
	if err != nil {
		return err
	}
	ok := map[string]bool{BirthdaysLayer: true, DaysLayer: true}
	for _, c := range readable {
		ok[c.ID] = true
	}
	seen := map[string]bool{}
	for _, id := range hidden {
		if !ok[id] {
			return fmt.Errorf("%w: %q is not a calendar you can see", ErrBad, id)
		}
		seen[id] = true
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM calendar_layers_hidden WHERE membership_id = ?`, me); err != nil {
		return err
	}
	for id := range seen {
		if _, err := tx.ExecContext(ctx, `INSERT INTO calendar_layers_hidden (membership_id, calendar_id) VALUES (?, ?)`, me, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}
