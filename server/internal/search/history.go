package search

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
)

// Filters are the saved parts of a Query other than its words.
type Filters struct {
	Modules []string  `json:"modules,omitempty"`
	Kinds   []string  `json:"kinds,omitempty"`
	Groups  []string  `json:"groups,omitempty"`
	From    time.Time `json:"from,omitempty"`
	To      time.Time `json:"to,omitempty"`
}

// Saved is a remembered search. It holds no result.
type Saved struct {
	ID      string
	Name    string // empty for a recent search
	Text    string
	Filters Filters
	At      time.Time
}

const (
	MaxRecent = 20
	MaxSaved  = 50
	MaxText   = 200
	MaxName   = 80
)

var (
	ErrBad      = errors.New("search: that does not look right")
	ErrNotFound = errors.New("search: no such saved search")
	ErrFull     = errors.New("search: too many saved searches")
)

// History keeps a person's recent and saved searches.
type History struct {
	DB  *sql.DB
	Now func() time.Time
}

func (h *History) now() time.Time {
	if h.Now != nil {
		return h.Now()
	}
	return time.Now()
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

// Remember notes a search as the person's latest. The same words and filters
// move to the front rather than repeat; only MaxRecent are kept.
func (h *History) Remember(ctx context.Context, accountID, text string, f Filters) error {
	text = strings.TrimSpace(text)
	if len(NewMatcher(text).terms) == 0 || len(text) > MaxText {
		return nil
	}
	fj, _ := json.Marshal(f)
	tx, err := h.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM search_history WHERE account_id = ? AND kind = 'recent' AND text = ? AND filters = ?`, accountID, text, string(fj)); err != nil {
		return err
	}
	now := h.now()
	if _, err := tx.ExecContext(ctx, `INSERT INTO search_history (id, account_id, kind, text, filters, created_at) VALUES (?, ?, 'recent', ?, ?, ?)`, ids.New("sch", now), accountID, text, string(fj), stamp(now)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM search_history WHERE account_id = ? AND kind = 'recent' AND id NOT IN (SELECT id FROM search_history WHERE account_id = ? AND kind = 'recent' ORDER BY created_at DESC, id DESC LIMIT ?)`, accountID, accountID, MaxRecent); err != nil {
		return err
	}
	return tx.Commit()
}

// Recent lists the person's recent searches, newest first.
func (h *History) Recent(ctx context.Context, accountID string) ([]Saved, error) {
	return h.list(ctx, accountID, "recent")
}

// Saved lists the person's saved searches, by name.
func (h *History) Saved(ctx context.Context, accountID string) ([]Saved, error) {
	return h.list(ctx, accountID, "saved")
}

func (h *History) list(ctx context.Context, accountID, kind string) ([]Saved, error) {
	order := "created_at DESC, id DESC"
	if kind == "saved" {
		order = "name COLLATE NOCASE, id"
	}
	rows, err := h.DB.QueryContext(ctx, `SELECT id, name, text, filters, created_at FROM search_history WHERE account_id = ? AND kind = ? ORDER BY `+order, accountID, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Saved{}
	for rows.Next() {
		var s Saved
		var fj, at string
		if err := rows.Scan(&s.ID, &s.Name, &s.Text, &fj, &at); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(fj), &s.Filters)
		s.At, _ = time.Parse(time.RFC3339Nano, at)
		out = append(out, s)
	}
	return out, rows.Err()
}

// Save keeps a search under a name.
func (h *History) Save(ctx context.Context, accountID, name, text string, f Filters) (Saved, error) {
	name, text = strings.TrimSpace(name), strings.TrimSpace(text)
	if name == "" || len(name) > MaxName || len(NewMatcher(text).terms) == 0 || len(text) > MaxText {
		return Saved{}, ErrBad
	}
	var n int
	if err := h.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM search_history WHERE account_id = ? AND kind = 'saved'`, accountID).Scan(&n); err != nil {
		return Saved{}, err
	}
	if n >= MaxSaved {
		return Saved{}, ErrFull
	}
	now := h.now()
	s := Saved{ID: ids.New("sch", now), Name: name, Text: text, Filters: f, At: now}
	fj, _ := json.Marshal(f)
	_, err := h.DB.ExecContext(ctx, `INSERT INTO search_history (id, account_id, kind, name, text, filters, created_at) VALUES (?, ?, 'saved', ?, ?, ?, ?)`, s.ID, accountID, name, text, string(fj), stamp(now))
	return s, err
}

// Forget removes one of the person's own saved or recent searches.
func (h *History) Forget(ctx context.Context, accountID, id string) error {
	r, err := h.DB.ExecContext(ctx, `DELETE FROM search_history WHERE id = ? AND account_id = ?`, id, accountID)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ClearRecent removes every recent search of the person's.
func (h *History) ClearRecent(ctx context.Context, accountID string) error {
	_, err := h.DB.ExecContext(ctx, `DELETE FROM search_history WHERE account_id = ? AND kind = 'recent'`, accountID)
	return err
}

// Suggest completes a half-typed word from the person's own recent searches,
// newest first. Nothing about any record is used.
func (h *History) Suggest(ctx context.Context, accountID, prefix string) ([]string, error) {
	prefix = strings.ToLower(strings.TrimSpace(prefix))
	if len(prefix) < MinTerm {
		return []string{}, nil
	}
	recent, err := h.Recent(ctx, accountID)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, r := range recent {
		if strings.HasPrefix(strings.ToLower(r.Text), prefix) && strings.ToLower(r.Text) != prefix {
			out = append(out, r.Text)
		}
		if len(out) == 5 {
			break
		}
	}
	return out, nil
}
