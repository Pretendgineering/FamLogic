// Package stores keeps each store's aisle order and groups a shopping checklist by it (spec 06AD,
// store aisle order). It changes how a list is shown and nothing else: a checklist's items and their
// own order are never touched, and a list with no store looks as it always did.
package stores

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
)

// Area is the permission area. Stores belong to the pantry and shopping area.
const Area = "pantry"

// Other is the heading for items with no known aisle.
const Other = "Other"

var (
	ErrNotAllowed = records.ErrNotAllowed
	ErrNotFound   = errors.New("not found")
	ErrBad        = errors.New("that is not valid")
)

// Checklists reads a checklist as the actor, so a list the actor cannot see is not found.
type Checklists interface {
	Get(ctx context.Context, a records.Actor, id string) (tasks.Task, error)
}

// Service keeps stores.
type Service struct {
	DB    *sql.DB
	Allow records.Authorize
	Lists Checklists
	Clock func() time.Time
}

// Store is one shop with its aisles in walking order, and the item names remembered for it.
type Store struct {
	ID     string      `json:"id"`
	Name   string      `json:"name"`
	Aisles []string    `json:"aisles"`
	Items  []KnownItem `json:"items"`
}

// KnownItem remembers which aisle an item name belongs to in one store.
type KnownItem struct {
	Name  string `json:"name"`
	Aisle string `json:"aisle"`
}

// Group is the items of one aisle, as checklist item ids in the list's own order.
type Group struct {
	Aisle   string   `json:"aisle"`
	ItemIDs []string `json:"itemIds"`
}

// Grouping is a checklist shown by a store's aisle order.
type Grouping struct {
	StoreID string  `json:"storeId"`
	Store   string  `json:"store"`
	Groups  []Group `json:"groups"`
}

func (s *Service) now() time.Time {
	if s.Clock != nil {
		return s.Clock()
	}
	return time.Now()
}

func (s *Service) may(ctx context.Context, a records.Actor, action string) bool {
	if s.Allow == nil {
		return false
	}
	ok, err := s.Allow(ctx, a.AccountID, a.GroupID, Area, action)
	return err == nil && ok
}

func word(s string, max int) (string, bool) {
	s = strings.TrimSpace(s)
	return s, s != "" && utf8.RuneCountInString(s) <= max && !strings.ContainsAny(s, "\x00\n\r")
}

func key(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

func cleanAisles(in []string) ([]string, bool) {
	out := []string{}
	seen := map[string]bool{}
	for _, x := range in {
		w, ok := word(x, 60)
		if !ok || key(w) == key(Other) || seen[key(w)] {
			return nil, false
		}
		seen[key(w)] = true
		out = append(out, w)
	}
	return out, len(out) <= 60
}

func (s *Service) load(ctx context.Context, group, id string) (Store, error) {
	var st Store
	var raw string
	err := s.DB.QueryRowContext(ctx, `SELECT id, name, aisles FROM shop_stores WHERE id = ? AND group_id = ?`, id, group).Scan(&st.ID, &st.Name, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return Store{}, ErrNotFound
	}
	if err != nil {
		return Store{}, err
	}
	st.Aisles = []string{}
	_ = json.Unmarshal([]byte(raw), &st.Aisles)
	st.Items = []KnownItem{}
	rows, err := s.DB.QueryContext(ctx, `SELECT item, aisle FROM shop_store_items WHERE store_id = ? ORDER BY item_key`, id)
	if err != nil {
		return Store{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var k KnownItem
		if err := rows.Scan(&k.Name, &k.Aisle); err != nil {
			return Store{}, err
		}
		st.Items = append(st.Items, k)
	}
	return st, rows.Err()
}

// List returns the group's stores for anyone who may view the pantry area.
func (s *Service) List(ctx context.Context, a records.Actor) ([]Store, error) {
	if !s.may(ctx, a, "view") {
		return nil, ErrNotAllowed
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM shop_stores WHERE group_id = ? ORDER BY lower(name)`, a.GroupID)
	if err != nil {
		return nil, err
	}
	var idsList []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		idsList = append(idsList, id)
	}
	rows.Close()
	out := []Store{}
	for _, id := range idsList {
		st, err := s.load(ctx, a.GroupID, id)
		if err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, nil
}

// Add makes a store. Needs edit_shared on the pantry area.
func (s *Service) Add(ctx context.Context, a records.Actor, name string) (Store, error) {
	if !s.may(ctx, a, "edit_shared") {
		return Store{}, ErrNotAllowed
	}
	n, ok := word(name, 60)
	if !ok {
		return Store{}, ErrBad
	}
	var have int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM shop_stores WHERE group_id = ?`, a.GroupID).Scan(&have); err != nil {
		return Store{}, err
	}
	if have >= 30 {
		return Store{}, ErrBad
	}
	id := ids.New("shs", s.now())
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO shop_stores (id, group_id, name, aisles, created_at) VALUES (?, ?, ?, '[]', ?)`, id, a.GroupID, n, s.now().UTC().Format(time.RFC3339)); err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return Store{}, ErrBad
		}
		return Store{}, err
	}
	return s.load(ctx, a.GroupID, id)
}

// Update renames a store and replaces its aisle order. An aisle that is dropped sends its remembered
// items back to Other, because they are forgotten rather than moved.
func (s *Service) Update(ctx context.Context, a records.Actor, id, name string, aisles []string) (Store, error) {
	if !s.may(ctx, a, "edit_shared") {
		return Store{}, ErrNotAllowed
	}
	cur, err := s.load(ctx, a.GroupID, id)
	if err != nil {
		return Store{}, err
	}
	n, ok := word(name, 60)
	clean, ok2 := cleanAisles(aisles)
	if !ok || !ok2 {
		return Store{}, ErrBad
	}
	raw, _ := json.Marshal(clean)
	if _, err := s.DB.ExecContext(ctx, `UPDATE shop_stores SET name = ?, aisles = ? WHERE id = ? AND group_id = ?`, n, string(raw), id, a.GroupID); err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return Store{}, ErrBad
		}
		return Store{}, err
	}
	keep := map[string]string{}
	for _, x := range clean {
		keep[key(x)] = x
	}
	for _, k := range cur.Items {
		if keep[key(k.Aisle)] == "" {
			if _, err := s.DB.ExecContext(ctx, `DELETE FROM shop_store_items WHERE store_id = ? AND item_key = ?`, id, key(k.Name)); err != nil {
				return Store{}, err
			}
		} else if keep[key(k.Aisle)] != k.Aisle {
			if _, err := s.DB.ExecContext(ctx, `UPDATE shop_store_items SET aisle = ? WHERE store_id = ? AND item_key = ?`, keep[key(k.Aisle)], id, key(k.Name)); err != nil {
				return Store{}, err
			}
		}
	}
	return s.load(ctx, a.GroupID, id)
}

// Remove deletes a store, its remembered items and its links to checklists. The checklists are kept
// and simply show as they did before.
func (s *Service) Remove(ctx context.Context, a records.Actor, id string) error {
	if !s.may(ctx, a, "edit_shared") {
		return ErrNotAllowed
	}
	if _, err := s.load(ctx, a.GroupID, id); err != nil {
		return err
	}
	for _, q := range []string{`DELETE FROM shop_store_items WHERE store_id = ?`, `DELETE FROM checklist_stores WHERE store_id = ?`, `DELETE FROM shop_stores WHERE id = ?`} {
		if _, err := s.DB.ExecContext(ctx, q, id); err != nil {
			return err
		}
	}
	return nil
}

// SetItem remembers which aisle an item name belongs to in a store, or forgets it when aisle is empty.
// The aisle must be one of the store's aisles.
func (s *Service) SetItem(ctx context.Context, a records.Actor, id, item, aisle string) (Store, error) {
	if !s.may(ctx, a, "edit_shared") {
		return Store{}, ErrNotAllowed
	}
	st, err := s.load(ctx, a.GroupID, id)
	if err != nil {
		return Store{}, err
	}
	n, ok := word(item, 80)
	if !ok {
		return Store{}, ErrBad
	}
	if strings.TrimSpace(aisle) == "" {
		if _, err := s.DB.ExecContext(ctx, `DELETE FROM shop_store_items WHERE store_id = ? AND item_key = ?`, id, key(n)); err != nil {
			return Store{}, err
		}
		return s.load(ctx, a.GroupID, id)
	}
	match := ""
	for _, x := range st.Aisles {
		if key(x) == key(aisle) {
			match = x
		}
	}
	if match == "" {
		return Store{}, ErrBad
	}
	if len(st.Items) >= 2000 {
		return Store{}, ErrBad
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO shop_store_items (store_id, item_key, item, aisle) VALUES (?, ?, ?, ?) ON CONFLICT(store_id, item_key) DO UPDATE SET item = excluded.item, aisle = excluded.aisle`, id, key(n), n, match); err != nil {
		return Store{}, err
	}
	return s.load(ctx, a.GroupID, id)
}

// Link names the store a checklist is shopped at, or unlinks it when storeID is empty. The actor
// must be able to read the checklist and edit the pantry area.
func (s *Service) Link(ctx context.Context, a records.Actor, taskID, storeID string) (Grouping, error) {
	if !s.may(ctx, a, "edit_shared") {
		return Grouping{}, ErrNotAllowed
	}
	if _, err := s.readable(ctx, a, taskID); err != nil {
		return Grouping{}, err
	}
	if storeID == "" {
		if _, err := s.DB.ExecContext(ctx, `DELETE FROM checklist_stores WHERE task_id = ? AND group_id = ?`, taskID, a.GroupID); err != nil {
			return Grouping{}, err
		}
		return Grouping{Groups: []Group{}}, nil
	}
	if _, err := s.load(ctx, a.GroupID, storeID); err != nil {
		return Grouping{}, err
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO checklist_stores (task_id, group_id, store_id) VALUES (?, ?, ?) ON CONFLICT(task_id) DO UPDATE SET store_id = excluded.store_id`, taskID, a.GroupID, storeID); err != nil {
		return Grouping{}, err
	}
	return s.Grouped(ctx, a, taskID)
}

func (s *Service) readable(ctx context.Context, a records.Actor, taskID string) (tasks.Task, error) {
	if s.Lists == nil {
		return tasks.Task{}, ErrNotFound
	}
	t, err := s.Lists.Get(ctx, a, taskID)
	if err != nil {
		return tasks.Task{}, ErrNotFound
	}
	return t, nil
}

// Grouped shows a checklist by its store's aisle order: each aisle in order with the item ids that
// belong there (in the list's own order), then Other for the rest. A checklist with no store gets an
// empty answer and is shown as it always was. Needs to be able to read the checklist.
func (s *Service) Grouped(ctx context.Context, a records.Actor, taskID string) (Grouping, error) {
	if !s.may(ctx, a, "view") {
		return Grouping{}, ErrNotAllowed
	}
	t, err := s.readable(ctx, a, taskID)
	if err != nil {
		return Grouping{}, err
	}
	var storeID string
	err = s.DB.QueryRowContext(ctx, `SELECT store_id FROM checklist_stores WHERE task_id = ? AND group_id = ?`, taskID, a.GroupID).Scan(&storeID)
	if errors.Is(err, sql.ErrNoRows) {
		return Grouping{Groups: []Group{}}, nil
	}
	if err != nil {
		return Grouping{}, err
	}
	st, err := s.load(ctx, a.GroupID, storeID)
	if err != nil {
		return Grouping{}, err
	}
	// Longest remembered name contained in the item text wins, so "olive oil" beats "oil".
	known := append([]KnownItem(nil), st.Items...)
	sort.SliceStable(known, func(i, j int) bool { return len(known[i].Name) > len(known[j].Name) })
	byAisle := map[string][]string{}
	for _, it := range t.Items {
		aisle := Other
		text := key(it.Text)
		for _, k := range known {
			if strings.Contains(text, key(k.Name)) {
				aisle = k.Aisle
				break
			}
		}
		byAisle[aisle] = append(byAisle[aisle], it.ID)
	}
	out := Grouping{StoreID: st.ID, Store: st.Name, Groups: []Group{}}
	for _, ai := range st.Aisles {
		if ids := byAisle[ai]; len(ids) > 0 {
			out.Groups = append(out.Groups, Group{Aisle: ai, ItemIDs: ids})
		}
	}
	if ids := byAisle[Other]; len(ids) > 0 {
		out.Groups = append(out.Groups, Group{Aisle: Other, ItemIDs: ids})
	}
	return out, nil
}
