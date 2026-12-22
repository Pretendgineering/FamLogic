// Package pantry keeps what the household has on hand (spec 06AD). Stock is
// the sum of dated adjustments, each its own event with a reason. Checking a
// shopping line never changes stock; a purchase is confirmed on purpose.
package pantry

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Area is the permission area.
const Area = "pantry"

// Errors, safe to show.
var (
	ErrBad        = errors.New("that pantry entry is not valid")
	ErrNotAllowed = records.ErrNotAllowed
	ErrNotFound   = records.ErrNotFound
)

var reasons = map[string]bool{"purchase": true, "used": true, "discarded": true, "donated": true, "frozen": true, "correction": true}

// Item is something kept in stock.
type Item struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Unit     string  `json:"unit,omitempty"`
	Location string  `json:"location,omitempty"`
	Category string  `json:"category,omitempty"`
	Quantity float64 `json:"quantity"`
}

// Adjustment is one dated change to stock.
type Adjustment struct {
	ID     string  `json:"id"`
	ItemID string  `json:"itemId"`
	Delta  float64 `json:"delta"`
	Reason string  `json:"reason"`
	Note   string  `json:"note,omitempty"`
	By     string  `json:"by"`
	At     string  `json:"at"`
}

// Need is something a plan or a list wants, in a unit.
type Need struct {
	Name     string   `json:"name"`
	Quantity *float64 `json:"quantity,omitempty"`
	Unit     string   `json:"unit,omitempty"`
	ToTaste  bool     `json:"toTaste,omitempty"`
}

// Short is a need with what the pantry already covers taken off.
type Short struct {
	Need
	// Have is the stock in the same unit; Unsure is set when stock is held in a
	// different unit and so cannot be combined reliably.
	Have   float64 `json:"have"`
	Unsure bool    `json:"unsure,omitempty"`
}

// Purchase is one line of a confirmed shop.
type Purchase struct {
	Name     string
	Quantity float64
	Unit     string
	Location string
}

// Service runs the pantry.
type Service struct {
	DB    *sql.DB
	Allow records.Authorize
	Clock func() time.Time
}

func (s *Service) now() time.Time {
	if s.Clock != nil {
		return s.Clock()
	}
	return time.Now()
}

func (s *Service) may(ctx context.Context, a records.Actor, action string) bool {
	ok, err := s.Allow(ctx, a.AccountID, a.GroupID, Area, action)
	return err == nil && ok
}

func (s *Service) me(ctx context.Context, a records.Actor) (string, error) {
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM memberships WHERE group_id = ? AND account_id = ? AND removed_at IS NULL`, a.GroupID, a.AccountID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

func key(name, unit string) string {
	return strings.ToLower(strings.TrimSpace(name)) + "|" + strings.ToLower(strings.TrimSpace(unit))
}

func clean(t string, max int) (string, bool) {
	t = strings.TrimSpace(t)
	return t, len(t) <= max
}

// Items lists stock with quantities worked out from adjustments.
func (s *Service) Items(ctx context.Context, a records.Actor) ([]Item, error) {
	if _, err := s.me(ctx, a); err != nil {
		return nil, err
	}
	if !s.may(ctx, a, "view") {
		return nil, ErrNotAllowed
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT i.id, i.name, i.unit, i.location, i.category, COALESCE(SUM(x.delta), 0)
		FROM pantry_items i LEFT JOIN pantry_adjustments x ON x.item_id = i.id
		WHERE i.group_id = ? AND i.retired_at IS NULL GROUP BY i.id ORDER BY i.location, i.name, i.id`, a.GroupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Item{}
	for rows.Next() {
		var it Item
		if err := rows.Scan(&it.ID, &it.Name, &it.Unit, &it.Location, &it.Category, &it.Quantity); err != nil {
			return nil, err
		}
		it.Quantity = math.Round(it.Quantity*1000) / 1000
		out = append(out, it)
	}
	return out, rows.Err()
}

// AddItem makes a stock item with no stock yet. Needs create_shared.
func (s *Service) AddItem(ctx context.Context, a records.Actor, name, unit, location, category string) (Item, error) {
	if _, err := s.me(ctx, a); err != nil {
		return Item{}, err
	}
	if !s.may(ctx, a, "create_shared") {
		return Item{}, ErrNotAllowed
	}
	n, ok1 := clean(name, 160)
	u, ok2 := clean(unit, 24)
	l, ok3 := clean(location, 60)
	c, ok4 := clean(category, 60)
	if n == "" || !ok1 || !ok2 || !ok3 || !ok4 {
		return Item{}, fmt.Errorf("%w: a name is needed", ErrBad)
	}
	var existing string
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM pantry_items WHERE group_id = ? AND retired_at IS NULL AND lower(name) = lower(?) AND lower(unit) = lower(?) AND lower(location) = lower(?)`, a.GroupID, n, u, l).Scan(&existing)
	if err == nil {
		return Item{}, fmt.Errorf("%w: that item is already in the pantry", ErrBad)
	}
	it := Item{ID: ids.New("pi", s.now()), Name: n, Unit: u, Location: l, Category: c}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO pantry_items (id, group_id, name, unit, location, category, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		it.ID, a.GroupID, n, u, l, c, s.now().UTC().Format(time.RFC3339)); err != nil {
		return Item{}, err
	}
	return it, nil
}

// Adjust records a change to stock as its own event. Needs edit_shared. Stock
// never goes below zero; use a correction to set what is really there.
func (s *Service) Adjust(ctx context.Context, a records.Actor, itemID string, delta float64, reason, note string) (Item, error) {
	me, err := s.me(ctx, a)
	if err != nil {
		return Item{}, err
	}
	if !s.may(ctx, a, "edit_shared") {
		return Item{}, ErrNotAllowed
	}
	if !reasons[reason] || delta == 0 || math.IsNaN(delta) || math.IsInf(delta, 0) || math.Abs(delta) > 100000 || len(note) > 200 {
		return Item{}, fmt.Errorf("%w: a change, and a reason from purchase, used, discarded, donated, frozen or correction", ErrBad)
	}
	items, err := s.Items(ctx, a)
	if err != nil {
		return Item{}, err
	}
	var cur *Item
	for i := range items {
		if items[i].ID == itemID {
			cur = &items[i]
		}
	}
	if cur == nil {
		return Item{}, ErrNotFound
	}
	if cur.Quantity+delta < -0.0005 {
		return Item{}, fmt.Errorf("%w: there is only %v of that to take off", ErrBad, cur.Quantity)
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO pantry_adjustments (id, item_id, delta, reason, note, by_member, at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		ids.New("pa", s.now()), itemID, delta, reason, note, me, s.now().UTC().Format(time.RFC3339)); err != nil {
		return Item{}, err
	}
	cur.Quantity = math.Round((cur.Quantity+delta)*1000) / 1000
	return *cur, nil
}

// History lists an item's adjustments, newest first.
func (s *Service) History(ctx context.Context, a records.Actor, itemID string) ([]Adjustment, error) {
	if _, err := s.me(ctx, a); err != nil {
		return nil, err
	}
	if !s.may(ctx, a, "view") {
		return nil, ErrNotAllowed
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM pantry_items WHERE id = ? AND group_id = ?`, itemID, a.GroupID).Scan(&n); err != nil || n != 1 {
		return nil, ErrNotFound
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, item_id, delta, reason, note, by_member, at FROM pantry_adjustments WHERE item_id = ? ORDER BY at DESC, id DESC`, itemID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Adjustment{}
	for rows.Next() {
		var x Adjustment
		if err := rows.Scan(&x.ID, &x.ItemID, &x.Delta, &x.Reason, &x.Note, &x.By, &x.At); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// Retire removes an item from the pantry, keeping its history. Needs edit_shared.
func (s *Service) Retire(ctx context.Context, a records.Actor, itemID string) error {
	if _, err := s.me(ctx, a); err != nil {
		return err
	}
	if !s.may(ctx, a, "edit_shared") {
		return ErrNotAllowed
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE pantry_items SET retired_at = ? WHERE id = ? AND group_id = ? AND retired_at IS NULL`, s.now().UTC().Format(time.RFC3339), itemID, a.GroupID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return ErrNotFound
	}
	return nil
}

// ConfirmPurchase records what actually came home as purchases, adding stock
// items that are new. Nothing here follows from checking a list item: this is
// the separate, confirmed step. Needs edit_shared (and create_shared for new items).
func (s *Service) ConfirmPurchase(ctx context.Context, a records.Actor, buys []Purchase) ([]Item, error) {
	if _, err := s.me(ctx, a); err != nil {
		return nil, err
	}
	if !s.may(ctx, a, "edit_shared") {
		return nil, ErrNotAllowed
	}
	if len(buys) == 0 || len(buys) > 200 {
		return nil, fmt.Errorf("%w: one to 200 lines", ErrBad)
	}
	for _, b := range buys {
		if strings.TrimSpace(b.Name) == "" || b.Quantity <= 0 || b.Quantity > 100000 || math.IsNaN(b.Quantity) {
			return nil, fmt.Errorf("%w: each line needs a name and an amount above zero", ErrBad)
		}
	}
	out := []Item{}
	for _, b := range buys {
		items, err := s.Items(ctx, a)
		if err != nil {
			return nil, err
		}
		var found string
		for _, it := range items {
			if key(it.Name, it.Unit) == key(b.Name, b.Unit) && (b.Location == "" || strings.EqualFold(it.Location, b.Location) || it.Location == "") {
				found = it.ID
				break
			}
		}
		if found == "" {
			it, err := s.AddItem(ctx, a, b.Name, b.Unit, b.Location, "")
			if err != nil {
				return nil, err
			}
			found = it.ID
		}
		it, err := s.Adjust(ctx, a, found, b.Quantity, "purchase", "")
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, nil
}

// Shortages takes what the pantry holds off a list of needs. Needs in a unit
// the pantry does not hold are kept whole and marked unsure when the pantry
// has the same thing in another unit, so nothing is converted by guesswork.
func (s *Service) Shortages(ctx context.Context, a records.Actor, needs []Need) ([]Short, error) {
	items, err := s.Items(ctx, a)
	if err != nil {
		return nil, err
	}
	have := map[string]float64{}
	byName := map[string]bool{}
	for _, it := range items {
		have[key(it.Name, it.Unit)] += it.Quantity
		if it.Quantity > 0 {
			byName[strings.ToLower(strings.TrimSpace(it.Name))] = true
		}
	}
	out := []Short{}
	for _, n := range needs {
		sh := Short{Need: n}
		if n.ToTaste || n.Quantity == nil {
			if !byName[strings.ToLower(strings.TrimSpace(n.Name))] {
				out = append(out, sh)
			}
			continue
		}
		h := have[key(n.Name, n.Unit)]
		sh.Have = h
		if h == 0 && byName[strings.ToLower(strings.TrimSpace(n.Name))] {
			sh.Unsure = true
		}
		if rest := *n.Quantity - h; rest > 0.0005 {
			q := math.Round(rest*1000) / 1000
			sh.Quantity = &q
			out = append(out, sh)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}
