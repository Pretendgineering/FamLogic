// Package meals is the meal plan (spec 06AB, 06AC): a week of slots, each
// holding a simple description or a recipe pinned at the revision it was
// planned with. The shopping preview is worked out from the plan when asked,
// so moving a meal never leaves duplicate ingredients behind. No nutrition or
// food log is kept here.
package meals

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/pantry"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/polls"
	"github.com/pretendgineering/famlogic/server/internal/recipes"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
)

// Area is the permission area.
const Area = "meals"

// Errors, safe to show.
var (
	ErrBad        = errors.New("that meal is not valid")
	ErrNotAllowed = records.ErrNotAllowed
	ErrNotFound   = records.ErrNotFound
)

// DefaultSlots are used until a planner chooses others.
var DefaultSlots = []string{"Breakfast", "Lunch", "Dinner"}

// Entry is one planned meal.
type Entry struct {
	ID         string `json:"id"`
	Day        string `json:"day"`
	Slot       string `json:"slot"`
	Title      string `json:"title"`
	RecipeID   string `json:"recipeId,omitempty"`
	RecipeRev  int    `json:"recipeRev,omitempty"`
	Servings   int    `json:"servings"`
	LeftoverOf string `json:"leftoverOf,omitempty"`
	CookID     string `json:"cookId,omitempty"`
	// NewerRev is set when the recipe has a later revision than the one planned.
	NewerRev int `json:"newerRev,omitempty"`
	// Swaps are ingredients this one meal uses instead of the recipe's. They change this meal's
	// shopping lines only, never the recipe, and never clear a dietary warning.
	Swaps []Variation `json:"swaps,omitempty"`
}

// Variation is one swap recorded on one meal: use this instead of that.
type Variation struct {
	InsteadOf string `json:"insteadOf"`
	Use       string `json:"use"`
}

// Input plans a meal.
type Input struct {
	Day        string
	Slot       string
	Title      string
	RecipeID   string
	Servings   int
	LeftoverOf string
}

// PreviewLine is one ingredient the plan needs.
type PreviewLine struct {
	// SwappedFor is the recipe's own ingredient when a meal swaps it for this one.
	SwappedFor string   `json:"swappedFor,omitempty"`
	Name       string   `json:"name"`
	Quantity   *float64 `json:"quantity,omitempty"`
	Unit       string   `json:"unit,omitempty"`
	ToTaste    bool     `json:"toTaste,omitempty"`
	// Meals names the planned meals that need it.
	Meals []string `json:"meals"`
}

// Service runs the meal plan.
type Service struct {
	DB      *sql.DB
	Allow   records.Authorize
	Recipes *recipes.Service
	// Lists and Stock are optional: without them the handoff to a checklist is off.
	Lists Checklists
	Stock Stock
	// Rotation lets cooks follow a chore's rotation. Without it cooks are set by hand.
	Rotation Rotations
	Clock    func() time.Time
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

func validDay(d string) bool {
	_, err := time.Parse("2006-01-02", d)
	return err == nil
}

// Slots returns the group's meal slots in order.
func (s *Service) Slots(ctx context.Context, a records.Actor) ([]string, error) {
	if _, err := s.me(ctx, a); err != nil {
		return nil, err
	}
	if !s.may(ctx, a, "view") {
		return nil, ErrNotAllowed
	}
	return s.slots(ctx, a.GroupID)
}

func (s *Service) slots(ctx context.Context, groupID string) ([]string, error) {
	var raw string
	err := s.DB.QueryRowContext(ctx, `SELECT slots FROM meal_settings WHERE group_id = ?`, groupID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return append([]string{}, DefaultSlots...), nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	_ = json.Unmarshal([]byte(raw), &out)
	return out, nil
}

// SetSlots chooses the meal slots. Needs create_shared.
func (s *Service) SetSlots(ctx context.Context, a records.Actor, slots []string) ([]string, error) {
	if _, err := s.me(ctx, a); err != nil {
		return nil, err
	}
	if !s.may(ctx, a, "create_shared") {
		return nil, ErrNotAllowed
	}
	seen := map[string]bool{}
	for i, x := range slots {
		x = strings.TrimSpace(x)
		slots[i] = x
		if x == "" || len(x) > 40 || seen[strings.ToLower(x)] {
			return nil, fmt.Errorf("%w: slots need distinct names of up to 40 characters", ErrBad)
		}
		seen[strings.ToLower(x)] = true
	}
	if len(slots) == 0 || len(slots) > 8 {
		return nil, fmt.Errorf("%w: one to eight slots", ErrBad)
	}
	raw, _ := json.Marshal(slots)
	_, err := s.DB.ExecContext(ctx, `INSERT INTO meal_settings (group_id, slots) VALUES (?, ?) ON CONFLICT (group_id) DO UPDATE SET slots = excluded.slots`, a.GroupID, string(raw))
	return slots, err
}

func (s *Service) slotOK(ctx context.Context, groupID, slot string) error {
	list, err := s.slots(ctx, groupID)
	if err != nil {
		return err
	}
	for _, x := range list {
		if x == slot {
			return nil
		}
	}
	return fmt.Errorf("%w: that slot is not one of the group's meal slots", ErrBad)
}

// Plan puts a meal in a slot. A recipe is pinned at its latest revision. A
// leftover points at an earlier entry and adds no ingredients; it does not
// say anyone ate the original dinner. Needs create_shared.
func (s *Service) Plan(ctx context.Context, a records.Actor, in Input) (Entry, error) {
	me, err := s.me(ctx, a)
	if err != nil {
		return Entry{}, err
	}
	if !s.may(ctx, a, "create_shared") {
		return Entry{}, ErrNotAllowed
	}
	if !validDay(in.Day) {
		return Entry{}, fmt.Errorf("%w: the day is written 2026-12-25", ErrBad)
	}
	if err := s.slotOK(ctx, a.GroupID, in.Slot); err != nil {
		return Entry{}, err
	}
	e := Entry{ID: ids.New("ml", s.now()), Day: in.Day, Slot: in.Slot, Title: strings.TrimSpace(in.Title), Servings: in.Servings, LeftoverOf: in.LeftoverOf}
	if in.RecipeID != "" {
		r, err := s.Recipes.Get(ctx, a, in.RecipeID, 0)
		if err != nil {
			return Entry{}, err
		}
		e.RecipeID, e.RecipeRev = r.ID, r.Rev
		if e.Title == "" {
			e.Title = r.Title
		}
		if e.Servings == 0 {
			e.Servings = r.Servings
		}
	}
	if in.LeftoverOf != "" {
		var n int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM meal_entries WHERE id = ? AND group_id = ? AND removed_at IS NULL`, in.LeftoverOf, a.GroupID).Scan(&n); err != nil || n != 1 {
			return Entry{}, fmt.Errorf("%w: the leftover must come from a planned meal", ErrBad)
		}
	}
	if e.Title == "" || len(e.Title) > 160 || e.Servings < 1 || e.Servings > 200 {
		return Entry{}, fmt.Errorf("%w: a description or recipe, and servings of 1 to 200, are needed", ErrBad)
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO meal_entries (id, group_id, day, slot, title, recipe_id, recipe_rev, servings, leftover_of, created_by, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.ID, a.GroupID, e.Day, e.Slot, e.Title, e.RecipeID, e.RecipeRev, e.Servings, e.LeftoverOf, me, s.now().UTC().Format(time.RFC3339)); err != nil {
		return Entry{}, err
	}
	return e, nil
}

func (s *Service) entry(ctx context.Context, groupID, id string) (Entry, error) {
	var e Entry
	var raw string
	err := s.DB.QueryRowContext(ctx, `SELECT id, day, slot, title, recipe_id, recipe_rev, servings, leftover_of, cook_id, swaps FROM meal_entries WHERE id = ? AND group_id = ? AND removed_at IS NULL`, id, groupID).
		Scan(&e.ID, &e.Day, &e.Slot, &e.Title, &e.RecipeID, &e.RecipeRev, &e.Servings, &e.LeftoverOf, &e.CookID, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return Entry{}, ErrNotFound
	}
	if err == nil && raw != "" && raw != "[]" {
		_ = json.Unmarshal([]byte(raw), &e.Swaps)
	}
	return e, err
}

// Move changes a meal's day and slot. Needs edit_shared. The plan's shopping
// preview is recomputed from the entries, so nothing is duplicated.
func (s *Service) Move(ctx context.Context, a records.Actor, id, day, slot string) (Entry, error) {
	if _, err := s.me(ctx, a); err != nil {
		return Entry{}, err
	}
	if !s.may(ctx, a, "edit_shared") {
		return Entry{}, ErrNotAllowed
	}
	if !validDay(day) {
		return Entry{}, fmt.Errorf("%w: the day is written 2026-12-25", ErrBad)
	}
	if err := s.slotOK(ctx, a.GroupID, slot); err != nil {
		return Entry{}, err
	}
	if _, err := s.entry(ctx, a.GroupID, id); err != nil {
		return Entry{}, err
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE meal_entries SET day = ?, slot = ? WHERE id = ?`, day, slot, id); err != nil {
		return Entry{}, err
	}
	return s.entry(ctx, a.GroupID, id)
}

// SetServings changes how many a meal is for. Needs edit_shared.
func (s *Service) SetServings(ctx context.Context, a records.Actor, id string, servings int) (Entry, error) {
	if _, err := s.me(ctx, a); err != nil {
		return Entry{}, err
	}
	if !s.may(ctx, a, "edit_shared") {
		return Entry{}, ErrNotAllowed
	}
	if servings < 1 || servings > 200 {
		return Entry{}, fmt.Errorf("%w: servings are 1 to 200", ErrBad)
	}
	if _, err := s.entry(ctx, a.GroupID, id); err != nil {
		return Entry{}, err
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE meal_entries SET servings = ? WHERE id = ?`, servings, id); err != nil {
		return Entry{}, err
	}
	return s.entry(ctx, a.GroupID, id)
}

// UseLatestRecipe deliberately moves a meal to the recipe's newest revision.
// Needs edit_shared. Editing a recipe never does this on its own.
func (s *Service) UseLatestRecipe(ctx context.Context, a records.Actor, id string) (Entry, error) {
	if _, err := s.me(ctx, a); err != nil {
		return Entry{}, err
	}
	if !s.may(ctx, a, "edit_shared") {
		return Entry{}, ErrNotAllowed
	}
	e, err := s.entry(ctx, a.GroupID, id)
	if err != nil {
		return Entry{}, err
	}
	if e.RecipeID == "" {
		return Entry{}, fmt.Errorf("%w: this meal has no recipe", ErrBad)
	}
	r, err := s.Recipes.Get(ctx, a, e.RecipeID, 0)
	if err != nil {
		return Entry{}, err
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE meal_entries SET recipe_rev = ? WHERE id = ?`, r.Rev, id); err != nil {
		return Entry{}, err
	}
	return s.entry(ctx, a.GroupID, id)
}

// AssignCook says who cooks a meal; an empty member clears it. Needs assign.
func (s *Service) AssignCook(ctx context.Context, a records.Actor, id, member string) (Entry, error) {
	if _, err := s.me(ctx, a); err != nil {
		return Entry{}, err
	}
	if !s.may(ctx, a, "assign") {
		return Entry{}, ErrNotAllowed
	}
	if _, err := s.entry(ctx, a.GroupID, id); err != nil {
		return Entry{}, err
	}
	if member != "" {
		var n int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, member, a.GroupID).Scan(&n); err != nil || n != 1 {
			return Entry{}, ErrNotFound
		}
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE meal_entries SET cook_id = ? WHERE id = ?`, member, id); err != nil {
		return Entry{}, err
	}
	return s.entry(ctx, a.GroupID, id)
}

// Remove takes a meal off the plan. Needs edit_shared.
func (s *Service) Remove(ctx context.Context, a records.Actor, id string) error {
	if _, err := s.me(ctx, a); err != nil {
		return err
	}
	if !s.may(ctx, a, "edit_shared") {
		return ErrNotAllowed
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE meal_entries SET removed_at = ? WHERE id = ? AND group_id = ? AND removed_at IS NULL`, s.now().UTC().Format(time.RFC3339), id, a.GroupID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return ErrNotFound
	}
	return nil
}

// Week lists the meals from a start day for a number of days (1 to 31).
func (s *Service) Week(ctx context.Context, a records.Actor, from string, days int) ([]Entry, error) {
	if _, err := s.me(ctx, a); err != nil {
		return nil, err
	}
	if !s.may(ctx, a, "view") {
		return nil, ErrNotAllowed
	}
	start, err := time.Parse("2006-01-02", from)
	if err != nil || days < 1 || days > 31 {
		return nil, fmt.Errorf("%w: a start day such as 2026-12-21 and 1 to 31 days", ErrBad)
	}
	end := start.AddDate(0, 0, days-1).Format("2006-01-02")
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM meal_entries WHERE group_id = ? AND day BETWEEN ? AND ? AND removed_at IS NULL ORDER BY day, slot, created_at, id`, a.GroupID, from, end)
	if err != nil {
		return nil, err
	}
	var idl []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		idl = append(idl, id)
	}
	rows.Close()
	order, _ := s.slots(ctx, a.GroupID)
	pos := map[string]int{}
	for i, x := range order {
		pos[x] = i
	}
	out := []Entry{}
	for _, id := range idl {
		e, err := s.entry(ctx, a.GroupID, id)
		if err != nil {
			return nil, err
		}
		if e.RecipeID != "" {
			if r, err := s.Recipes.Get(ctx, a, e.RecipeID, 0); err == nil && r.Rev > e.RecipeRev {
				e.NewerRev = r.Rev
			}
		}
		out = append(out, e)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Day != out[j].Day {
			return out[i].Day < out[j].Day
		}
		return pos[out[i].Slot] < pos[out[j].Slot]
	})
	return out, nil
}

// PlannedWeeks lists the Mondays of every week that has a planned meal, with no
// viewer: it is for the vault mirror, and the plan belongs to the whole group.
func (s *Service) PlannedWeeks(ctx context.Context, groupID string) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT DISTINCT day FROM meal_entries WHERE group_id = ? AND removed_at IS NULL ORDER BY day`, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[string]bool{}
	var out []string
	for rows.Next() {
		var day string
		if err := rows.Scan(&day); err != nil {
			return nil, err
		}
		d, err := time.Parse("2006-01-02", day)
		if err != nil {
			continue
		}
		mon := d.AddDate(0, 0, -((int(d.Weekday()) + 6) % 7)).Format("2006-01-02")
		if !seen[mon] {
			seen[mon] = true
			out = append(out, mon)
		}
	}
	return out, rows.Err()
}

// ScreenWeek lists the planned meals for a shared screen. The plan belongs to
// the whole group, so nothing is private; it runs with no account, so the
// caller must already have checked that the screen may show meals.
func (s *Service) ScreenWeek(ctx context.Context, groupID, from string, days int) ([]Entry, error) {
	start, err := time.Parse("2006-01-02", from)
	if err != nil || days < 1 || days > 31 {
		return nil, fmt.Errorf("%w: a start day such as 2026-12-21 and 1 to 31 days", ErrBad)
	}
	end := start.AddDate(0, 0, days-1).Format("2006-01-02")
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM meal_entries WHERE group_id = ? AND day BETWEEN ? AND ? AND removed_at IS NULL`, groupID, from, end)
	if err != nil {
		return nil, err
	}
	var idl []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		idl = append(idl, id)
	}
	rows.Close()
	order, _ := s.slots(ctx, groupID)
	pos := map[string]int{}
	for i, x := range order {
		pos[x] = i
	}
	out := []Entry{}
	for _, id := range idl {
		e, err := s.entry(ctx, groupID, id)
		if err != nil {
			return nil, err
		}
		e.CookID, e.RecipeID, e.RecipeRev = "", "", 0
		out = append(out, e)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Day != out[j].Day {
			return out[i].Day < out[j].Day
		}
		return pos[out[i].Slot] < pos[out[j].Slot]
	})
	return out, nil
}

// Preview adds up the ingredients the planned meals need. Each meal uses the
// recipe revision it pinned, scaled to its servings. Leftovers add nothing.
// Nothing is changed and no stock is touched.
func (s *Service) Preview(ctx context.Context, a records.Actor, from string, days int) ([]PreviewLine, error) {
	entries, err := s.Week(ctx, a, from, days)
	if err != nil {
		return nil, err
	}
	type key struct{ name, unit string }
	idx := map[key]*PreviewLine{}
	var order []key
	for _, e := range entries {
		if e.RecipeID == "" || e.LeftoverOf != "" {
			continue
		}
		r, err := s.Recipes.Get(ctx, a, e.RecipeID, e.RecipeRev)
		if err != nil {
			continue // a recipe the planner can no longer see adds nothing
		}
		ing, err := recipes.Scale(r, e.Servings)
		if err != nil {
			return nil, err
		}
		for _, g := range ing {
			name, from := g.Name, ""
			for _, v := range e.Swaps {
				if strings.EqualFold(strings.TrimSpace(v.InsteadOf), strings.TrimSpace(g.Name)) {
					name, from = v.Use, g.Name
					break
				}
			}
			k := key{strings.ToLower(strings.TrimSpace(name)), strings.ToLower(g.Unit)}
			l := idx[k]
			if l == nil {
				l = &PreviewLine{Name: name, Unit: g.Unit, ToTaste: g.ToTaste, Meals: []string{}}
				if from != "" {
					l.SwappedFor = from
				}
				idx[k] = l
				order = append(order, k)
			}
			if g.Quantity != nil && !g.ToTaste {
				q := *g.Quantity
				if l.Quantity != nil {
					q += *l.Quantity
				}
				l.Quantity = &q
				l.ToTaste = false
			}
			l.Meals = append(l.Meals, e.Title)
		}
	}
	out := []PreviewLine{}
	for _, k := range order {
		out = append(out, *idx[k])
	}
	return out, nil
}

// Get returns one planned meal.
func (s *Service) Get(ctx context.Context, a records.Actor, id string) (Entry, error) {
	if _, err := s.me(ctx, a); err != nil {
		return Entry{}, err
	}
	if !s.may(ctx, a, "view") {
		return Entry{}, ErrNotAllowed
	}
	return s.entry(ctx, a.GroupID, id)
}

// Checklists is the part of the task service the handoff needs.
type Checklists interface {
	Get(ctx context.Context, a records.Actor, id string) (tasks.Task, error)
	Edit(ctx context.Context, a records.Actor, id string, base int, in tasks.EditInput, changeID string) (tasks.Task, error)
}

// Rotations is the chore rotation the meal plan can share for its cooks.
type Rotations interface {
	PreviewTurns(ctx context.Context, a records.Actor, choreID string, dates []string) ([]string, error)
}

// Stock says what the pantry already covers.
type Stock interface {
	Shortages(ctx context.Context, a records.Actor, needs []pantry.Need) ([]pantry.Short, error)
}

func itemID(name, unit string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name + "-" + unit) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	return "meal-" + b.String()
}

func itemText(l PreviewLine) string {
	if l.ToTaste || l.Quantity == nil {
		if l.ToTaste {
			return l.Name + ", to taste"
		}
		return l.Name
	}
	q := fmt.Sprintf("%.3f", *l.Quantity)
	q = strings.TrimRight(strings.TrimRight(q, "0"), ".")
	if l.Unit != "" {
		return q + " " + l.Unit + " " + l.Name
	}
	return q + " " + l.Name
}

// SendToChecklist adds the plan's ingredients to a chosen checklist, once: a
// line already on the checklist from an earlier send is left alone, so sending
// twice, or after moving a meal, adds nothing twice. With onlyShort, what the
// pantry already covers is left out. It changes no stock.
func (s *Service) SendToChecklist(ctx context.Context, a records.Actor, taskID, from string, days int, onlyShort bool) (added, skipped int, err error) {
	if s.Lists == nil {
		return 0, 0, ErrNotFound
	}
	lines, err := s.Preview(ctx, a, from, days)
	if err != nil {
		return 0, 0, err
	}
	if onlyShort && s.Stock != nil {
		needs := make([]pantry.Need, 0, len(lines))
		for _, l := range lines {
			needs = append(needs, pantry.Need{Name: l.Name, Quantity: l.Quantity, Unit: l.Unit, ToTaste: l.ToTaste})
		}
		short, err := s.Stock.Shortages(ctx, a, needs)
		if err != nil {
			return 0, 0, err
		}
		keep := map[string]*float64{}
		for _, sh := range short {
			keep[itemID(sh.Name, sh.Unit)] = sh.Quantity
		}
		var rest []PreviewLine
		for _, l := range lines {
			if q, ok := keep[itemID(l.Name, l.Unit)]; ok {
				if q != nil {
					l.Quantity = q
				}
				rest = append(rest, l)
			}
		}
		lines = rest
	}
	t, err := s.Lists.Get(ctx, a, taskID)
	if err != nil {
		return 0, 0, err
	}
	if t.Kind != tasks.KindChecklist {
		return 0, 0, fmt.Errorf("%w: choose a checklist", ErrBad)
	}
	have := map[string]bool{}
	for _, it := range t.Items {
		have[it.ID] = true
	}
	items := append([]tasks.Item{}, t.Items...)
	for _, l := range lines {
		id := itemID(l.Name, l.Unit)
		if have[id] {
			skipped++
			continue
		}
		have[id] = true
		items = append(items, tasks.Item{ID: id, Text: itemText(l)})
		added++
	}
	if added == 0 {
		return 0, skipped, nil
	}
	if _, err := s.Lists.Edit(ctx, a, taskID, t.Revision, tasks.EditInput{Items: &items}, ids.New("ch", s.now())); err != nil {
		return 0, 0, err
	}
	return added, skipped, nil
}

// CookChore returns the chore whose rotation picks cooks, or "" for by hand.
func (s *Service) CookChore(ctx context.Context, a records.Actor) (string, error) {
	if _, err := s.me(ctx, a); err != nil {
		return "", err
	}
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT chore_id FROM meal_cook_links WHERE group_id = ?`, a.GroupID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// LinkCookChore chooses the chore whose rotation picks cooks; "" turns it off. Needs
// assign. It is the chore's own rotation, so there is no second rotation to edit.
func (s *Service) LinkCookChore(ctx context.Context, a records.Actor, choreID string) error {
	if _, err := s.me(ctx, a); err != nil {
		return err
	}
	if !s.may(ctx, a, "assign") {
		return ErrNotAllowed
	}
	if choreID != "" {
		if s.Rotation == nil {
			return ErrNotFound
		}
		if _, err := s.Rotation.PreviewTurns(ctx, a, choreID, nil); err != nil {
			return err
		}
	}
	if choreID == "" {
		_, err := s.DB.ExecContext(ctx, `DELETE FROM meal_cook_links WHERE group_id = ?`, a.GroupID)
		return err
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO meal_cook_links (group_id, chore_id, updated_at) VALUES (?, ?, ?)
		ON CONFLICT(group_id) DO UPDATE SET chore_id = excluded.chore_id, updated_at = excluded.updated_at`, a.GroupID, choreID, s.now().Format(time.RFC3339))
	return err
}

// FillCooks gives each meal in the range that has no cook the next person in the linked
// chore's rotation, one turn per day, skipping people who are away when the chore
// skips them. A cook already chosen by hand is never changed. It returns how many were
// set. The chore's own turn does not move.
func (s *Service) FillCooks(ctx context.Context, a records.Actor, from string, days int) (int, error) {
	if _, err := s.me(ctx, a); err != nil {
		return 0, err
	}
	if !s.may(ctx, a, "assign") {
		return 0, ErrNotAllowed
	}
	chore, err := s.CookChore(ctx, a)
	if err != nil {
		return 0, err
	}
	if chore == "" || s.Rotation == nil {
		return 0, fmt.Errorf("%w: link a chore's rotation first", ErrBad)
	}
	list, err := s.Week(ctx, a, from, days)
	if err != nil {
		return 0, err
	}
	var open []Entry
	dayset := map[string]bool{}
	var dates []string
	for _, e := range list {
		if e.CookID == "" {
			open = append(open, e)
			if !dayset[e.Day] {
				dayset[e.Day] = true
				dates = append(dates, e.Day)
			}
		}
	}
	if len(open) == 0 {
		return 0, nil
	}
	sort.Strings(dates)
	who, err := s.Rotation.PreviewTurns(ctx, a, chore, dates)
	if err != nil {
		return 0, err
	}
	byDay := map[string]string{}
	for i, d := range dates {
		byDay[d] = who[i]
	}
	set := 0
	for _, e := range open {
		if c := byDay[e.Day]; c != "" {
			if _, err := s.DB.ExecContext(ctx, `UPDATE meal_entries SET cook_id = ? WHERE id = ? AND cook_id = ''`, c, e.ID); err != nil {
				return set, err
			}
			set++
		}
	}
	return set, nil
}

// Host lets a poll hang off a planned meal ("Who's home for dinner?") without a second
// copy of the meal. A meal belongs to the whole group, so a poll on it follows that
// audience; a person who may not view the meal plan, or who is not in the meal's group,
// gets records.ErrNotFound.
func (s *Service) Host(ctx context.Context, a records.Actor, id string) (polls.HostInfo, error) {
	me, err := s.me(ctx, a)
	if err != nil || !s.may(ctx, a, "view") {
		return polls.HostInfo{}, records.ErrNotFound
	}
	if _, err := s.entry(ctx, a.GroupID, id); err != nil {
		return polls.HostInfo{}, records.ErrNotFound
	}
	return polls.HostInfo{Owner: me, Class: records.ClassShared, Audience: policy.Audience{Kind: policy.AudienceEveryone}}, nil
}
