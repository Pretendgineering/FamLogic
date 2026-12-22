package profiles

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
)

// Care kinds a pet's log accepts (06AQ).
var careKinds = map[string]time.Duration{
	// A repeat inside this window needs a deliberate confirmation: it is how
	// two people avoid feeding or medicating the same animal twice.
	"fed":      3 * time.Hour,
	"medicine": 6 * time.Hour,
	"walked":   0,
	"groomed":  0,
	"other":    0,
}

// ErrRecent means the same care was logged a moment ago; the caller shows who
// and when, and sends the entry again with confirm to log it anyway.
var ErrRecent = errors.New("this was already logged a moment ago")

// CareEntry is one line of a pet's care log.
type CareEntry struct {
	ID   string
	Kind string
	Note string
	By   string // membership id
	At   time.Time
}

// SetMemorial turns a pet's card into a memorial, or back. History and details
// stay; care stops: nothing more can be logged and no reminders run.
func (s *Service) SetMemorial(ctx context.Context, a Actor, id string, base int, memorial bool, changeID string) (Person, error) {
	p, me, err := s.card(ctx, a, id)
	if err != nil {
		return Person{}, err
	}
	if p.Species == "" {
		return Person{}, fmt.Errorf("%w: only a pet can have a memorial profile", ErrBad)
	}
	if err := s.canEdit(ctx, a, me, p); err != nil {
		return Person{}, err
	}
	if p.Memorial == memorial {
		return p, nil
	}
	res, err := s.Records.UpdateGranted(ctx, a, id, base, map[string]any{"memorial": memorial}, changeID, "-")
	if err != nil {
		return Person{}, err
	}
	return personOf(res.Record, me), nil
}

// LogCare records care given to a pet. Anyone who can see the card may log it
// (a child feeds the dog). A repeat of feeding or medicine inside its window is
// refused with ErrRecent and the earlier entry, unless confirm is set. A
// memorial pet takes no new care.
func (s *Service) LogCare(ctx context.Context, a Actor, profileID, kind, note string, confirm bool, changeID string) (CareEntry, *CareEntry, error) {
	window, ok := careKinds[kind]
	if !ok || !validText(note, 500) || changeID == "" {
		return CareEntry{}, nil, fmt.Errorf("%w: choose fed, walked, medicine, groomed or other, with a note of up to 500 characters", ErrBad)
	}
	p, me, err := s.card(ctx, a, profileID)
	if err != nil {
		return CareEntry{}, nil, err
	}
	if p.Species == "" {
		return CareEntry{}, nil, fmt.Errorf("%w: care is logged for pets", ErrBad)
	}
	if p.Memorial {
		return CareEntry{}, nil, fmt.Errorf("%w: this is a memorial profile; care has stopped", ErrBad)
	}
	var e CareEntry
	var at string
	err = s.DB.QueryRowContext(ctx, `SELECT id, kind, note, by_member, at FROM pet_care_log WHERE by_member = ? AND change_id = ?`, me, changeID).Scan(&e.ID, &e.Kind, &e.Note, &e.By, &at)
	if err == nil { // the same save sent again
		e.At, _ = time.Parse(time.RFC3339Nano, at)
		return e, nil, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return CareEntry{}, nil, err
	}
	now := s.now()
	if window > 0 && !confirm {
		var prev CareEntry
		var pat string
		err := s.DB.QueryRowContext(ctx, `SELECT id, kind, note, by_member, at FROM pet_care_log WHERE group_id = ? AND profile_id = ? AND kind = ? AND at > ? ORDER BY at DESC LIMIT 1`,
			a.GroupID, profileID, kind, now.Add(-window).Format(time.RFC3339Nano)).Scan(&prev.ID, &prev.Kind, &prev.Note, &prev.By, &pat)
		if err == nil {
			prev.At, _ = time.Parse(time.RFC3339Nano, pat)
			return CareEntry{}, &prev, ErrRecent
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return CareEntry{}, nil, err
		}
	}
	e = CareEntry{ID: ids.New("pcl", now), Kind: kind, Note: strings.TrimSpace(note), By: me, At: now}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO pet_care_log (id, group_id, profile_id, kind, note, by_member, at, change_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		e.ID, a.GroupID, profileID, kind, e.Note, me, now.Format(time.RFC3339Nano), changeID); err != nil {
		return CareEntry{}, nil, err
	}
	return e, nil, nil
}

// CareLog lists a pet's recent care, newest first, for anyone who can see the card.
func (s *Service) CareLog(ctx context.Context, a Actor, profileID string, limit int) ([]CareEntry, error) {
	if _, _, err := s.card(ctx, a, profileID); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, kind, note, by_member, at FROM pet_care_log WHERE group_id = ? AND profile_id = ? ORDER BY at DESC, id DESC LIMIT ?`, a.GroupID, profileID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CareEntry{}
	for rows.Next() {
		var e CareEntry
		var at string
		if err := rows.Scan(&e.ID, &e.Kind, &e.Note, &e.By, &at); err != nil {
			return nil, err
		}
		e.At, _ = time.Parse(time.RFC3339Nano, at)
		out = append(out, e)
	}
	return out, rows.Err()
}
