package pantry

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// A lot is one batch of an item with its own dates: a use-by day and a best-before day are kept apart and never
// treated alike, plus when it was bought and opened. Stock is still the sum of adjustments, so a lot adds no
// quantity of its own. A day passing never removes stock or marks a food unsafe: the person closes a lot on
// purpose, as used, discarded, donated or frozen, and that adjusts stock with the same reason.

// Lot is one open batch.
type Lot struct {
	ID         string
	ItemID     string
	Name       string // the item's name
	Unit       string
	Quantity   float64
	UseBy      string
	BestBefore string
	BoughtOn   string
	OpenedOn   string
	Note       string
	// Due is the earlier of the two dates, and DueKind says which it is. Days counts from today; below zero is past.
	Due     string
	DueKind string // use_by or best_before
	Days    int
}

// LotInput makes a lot.
type LotInput struct {
	Quantity                              float64
	UseBy, BestBefore, BoughtOn, OpenedOn string
	Note                                  string
}

var closings = map[string]bool{"used": true, "discarded": true, "donated": true, "frozen": true}

func validDay(d string) bool {
	if d == "" {
		return true
	}
	_, err := time.Parse("2006-01-02", d)
	return err == nil
}

func dueOf(use, best string) (string, string) {
	switch {
	case use != "" && (best == "" || use <= best):
		return use, "use_by"
	case best != "":
		return best, "best_before"
	}
	return "", ""
}

// AddLot records a batch of an item with its dates. Needs edit_shared. It adds no stock: record the purchase
// separately, or use Adjust.
func (s *Service) AddLot(ctx context.Context, a records.Actor, itemID string, in LotInput) (Lot, error) {
	me, err := s.me(ctx, a)
	if err != nil {
		return Lot{}, err
	}
	if !s.may(ctx, a, "edit_shared") {
		return Lot{}, ErrNotAllowed
	}
	if !(in.Quantity > 0) || math.IsInf(in.Quantity, 0) || in.Quantity > 100000 || len(in.Note) > 200 ||
		!validDay(in.UseBy) || !validDay(in.BestBefore) || !validDay(in.BoughtOn) || !validDay(in.OpenedOn) || (in.UseBy == "" && in.BestBefore == "") {
		return Lot{}, fmt.Errorf("%w: a quantity, and a use-by or best-before day that looks like 2026-12-31", ErrBad)
	}
	items, err := s.Items(ctx, a)
	if err != nil {
		return Lot{}, err
	}
	found := false
	for _, it := range items {
		found = found || it.ID == itemID
	}
	if !found {
		return Lot{}, ErrNotFound
	}
	var open int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM pantry_lots WHERE item_id = ? AND closed_at IS NULL`, itemID).Scan(&open); err != nil {
		return Lot{}, err
	}
	if open >= 50 {
		return Lot{}, fmt.Errorf("%w: up to 50 open batches of one item", ErrBad)
	}
	id := ids.New("pl", s.now())
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO pantry_lots (id, group_id, item_id, quantity, use_by, best_before, bought_on, opened_on, note, by_member, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, a.GroupID, itemID, in.Quantity, in.UseBy, in.BestBefore, in.BoughtOn, in.OpenedOn, in.Note, me, s.now().UTC().Format(time.RFC3339)); err != nil {
		return Lot{}, err
	}
	l, err := s.lot(ctx, a, id)
	return l, err
}

func (s *Service) lotsWhere(ctx context.Context, a records.Actor, where string, args ...any) ([]Lot, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT l.id, l.item_id, i.name, i.unit, l.quantity, l.use_by, l.best_before, l.bought_on, l.opened_on, l.note
		FROM pantry_lots l JOIN pantry_items i ON i.id = l.item_id
		WHERE l.group_id = ? AND l.closed_at IS NULL AND i.retired_at IS NULL `+where, append([]any{a.GroupID}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	today := s.now().UTC().Truncate(24 * time.Hour)
	out := []Lot{}
	for rows.Next() {
		var l Lot
		if err := rows.Scan(&l.ID, &l.ItemID, &l.Name, &l.Unit, &l.Quantity, &l.UseBy, &l.BestBefore, &l.BoughtOn, &l.OpenedOn, &l.Note); err != nil {
			return nil, err
		}
		l.Due, l.DueKind = dueOf(l.UseBy, l.BestBefore)
		if d, err := time.Parse("2006-01-02", l.Due); err == nil {
			l.Days = int(math.Round(d.Sub(today).Hours() / 24))
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Service) lot(ctx context.Context, a records.Actor, id string) (Lot, error) {
	ls, err := s.lotsWhere(ctx, a, `AND l.id = ?`, id)
	if err != nil {
		return Lot{}, err
	}
	if len(ls) == 0 {
		return Lot{}, ErrNotFound
	}
	return ls[0], nil
}

// Lots lists the open batches, soonest first. Within above zero keeps only those due in that many days or already
// past; zero lists them all.
func (s *Service) Lots(ctx context.Context, a records.Actor, within int) ([]Lot, error) {
	if _, err := s.me(ctx, a); err != nil {
		return nil, err
	}
	if !s.may(ctx, a, "view") {
		return nil, ErrNotAllowed
	}
	all, err := s.lotsWhere(ctx, a, "")
	if err != nil {
		return nil, err
	}
	out := all[:0]
	for _, l := range all {
		if within > 0 && (l.Due == "" || l.Days > within) {
			continue
		}
		out = append(out, l)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if (out[i].Due == "") != (out[j].Due == "") {
			return out[i].Due != ""
		}
		if out[i].Due != out[j].Due {
			return out[i].Due < out[j].Due
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

// CloseLot finishes a batch on purpose. The reason is used, discarded, donated or frozen, and stock goes down by
// the batch's quantity, or by what is left if that is less, with the same reason. Needs edit_shared.
func (s *Service) CloseLot(ctx context.Context, a records.Actor, id, how string) (Lot, Item, error) {
	me, err := s.me(ctx, a)
	if err != nil {
		return Lot{}, Item{}, err
	}
	if !s.may(ctx, a, "edit_shared") {
		return Lot{}, Item{}, ErrNotAllowed
	}
	if !closings[how] {
		return Lot{}, Item{}, fmt.Errorf("%w: used, discarded, donated or frozen", ErrBad)
	}
	l, err := s.lot(ctx, a, id)
	if err != nil {
		return Lot{}, Item{}, err
	}
	items, err := s.Items(ctx, a)
	if err != nil {
		return Lot{}, Item{}, err
	}
	var cur Item
	for _, it := range items {
		if it.ID == l.ItemID {
			cur = it
		}
	}
	take := math.Min(l.Quantity, cur.Quantity)
	res, err := s.DB.ExecContext(ctx, `UPDATE pantry_lots SET closed_at = ?, closed_by = ?, closed_how = ? WHERE id = ? AND closed_at IS NULL`,
		s.now().UTC().Format(time.RFC3339), me, how, id)
	if err != nil {
		return Lot{}, Item{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Lot{}, Item{}, ErrNotFound
	}
	if take > 0.0005 {
		if cur, err = s.Adjust(ctx, a, l.ItemID, -take, how, "from a batch"); err != nil {
			return Lot{}, Item{}, err
		}
	}
	return l, cur, nil
}

// DueSoon names the food in open batches due within the given days or already past their date,
// lower-cased and without repeats. It changes nothing. Needs view.
func (s *Service) DueSoon(ctx context.Context, a records.Actor, within int) ([]string, error) {
	if within <= 0 {
		within = 7
	}
	ls, err := s.Lots(ctx, a, within)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []string
	for _, l := range ls {
		n := strings.ToLower(strings.TrimSpace(l.Name))
		if n != "" && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out, nil
}
