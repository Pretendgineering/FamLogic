package main

// Meals' inventory: what the family has in, by category (Fridge, Freezer,
// Cupboard…), when each thing was added, what it costs over time, and (by barcode,
// from Open Food Facts, free and open) what's in it. Plus the reminders around food
// and fuel: a question after leaving a shop or a fuel station, and an end-of-day
// wrap-up for grown-ups.

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type MealBookPrice struct {
	Date  string  `json:"date"`
	Cost  float64 `json:"cost"`
	Store string  `json:"store,omitempty"`
}

// MealsHealth is a few facts from Open Food Facts, per 100 g.
type MealBookHealth struct {
	NutriScore string  `json:"nutriScore,omitempty"` // a…e
	NovaGroup  int     `json:"nova,omitempty"`       // 1…4: how processed
	Kcal       float64 `json:"kcal,omitempty"`
	Sugar      float64 `json:"sugar,omitempty"`
	Salt       float64 `json:"salt,omitempty"`
	Fat        float64 `json:"fat,omitempty"`
	Protein    float64 `json:"protein,omitempty"`
	Image      string  `json:"image,omitempty"`
}

type MealBookItem struct {
	ID       string          `json:"id"`
	Name     string          `json:"name"`
	Brand    string          `json:"brand,omitempty"`
	Category string          `json:"category"`
	Qty      float64         `json:"qty"`
	Unit     string          `json:"unit,omitempty"`
	Added    string          `json:"added"` // YYYY-MM-DD
	Barcode  string          `json:"barcode,omitempty"`
	Health   *MealBookHealth `json:"health,omitempty"`
	Prices   []MealBookPrice `json:"prices"`
	By       string          `json:"by,omitempty"`
}

var mealBookCategories = []string{"Fridge", "Freezer", "Cupboard", "Fruit and veg", "Bread and bakery", "Drinks", "Snacks", "Household", "Other"}

var barcodeRe = regexp.MustCompile(`^[0-9]{6,14}$`)

func (s *Store) MealBookItems() []MealBookItem {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]MealBookItem, 0, len(s.d.MealBook))
	for _, it := range s.d.MealBook {
		out = append(out, *it)
	}
	return out
}

func (s *Server) mealBookSetup(w http.ResponseWriter, me *Member) bool {
	if !s.store.Modules().Enabled["meals"] || me.level("meals") == LevelOff {
		writeError(w, http.StatusForbidden, "Meals isn't switched on for you")
		return false
	}
	return true
}

func canEditMealBook(me *Member) bool {
	return !me.Display && me.role() != RoleDependent && (isAdult(me) || levelAtLeast(me.level("meals"), LevelAdd))
}

// GET /api/pantry: everything in, the categories, and whether you may change it.
func (s *Server) handleMealBook(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.mealBookSetup(w, me) {
		return
	}
	items := s.store.MealBookItems()
	slices.SortFunc(items, func(a, b MealBookItem) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "categories": mealBookCategories, "canEdit": canEditMealBook(me)})
}

type mealBookBody struct {
	Name     *string         `json:"name"`
	Brand    *string         `json:"brand"`
	Category *string         `json:"category"`
	Qty      *float64        `json:"qty"`
	Unit     *string         `json:"unit"`
	Barcode  *string         `json:"barcode"`
	Health   *MealBookHealth `json:"health"`
	// A purchase: its cost (and where), added to the price history.
	Cost  *float64 `json:"cost"`
	Store string   `json:"store"`
	Date  string   `json:"date"`
}

func clip(s string, n int) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
	if utf8.RuneCountInString(s) > n {
		s = string([]rune(s)[:n])
	}
	return s
}

func (b mealBookBody) apply(it *MealBookItem) error {
	if b.Name != nil {
		if n := clip(*b.Name, 80); n != "" {
			it.Name = n
		}
	}
	if b.Brand != nil {
		it.Brand = clip(*b.Brand, 60)
	}
	if b.Category != nil {
		it.Category = clip(*b.Category, 30)
	}
	if it.Category == "" {
		it.Category = "Other"
	}
	if b.Qty != nil {
		if *b.Qty < 0 || *b.Qty > 10000 {
			return fmt.Errorf("how many: 0 to 10,000")
		}
		it.Qty = *b.Qty
	}
	if b.Unit != nil {
		it.Unit = clip(*b.Unit, 12)
	}
	if b.Barcode != nil {
		if *b.Barcode != "" && !barcodeRe.MatchString(*b.Barcode) {
			return fmt.Errorf("a barcode is 6 to 14 digits")
		}
		it.Barcode = *b.Barcode
	}
	if b.Health != nil {
		it.Health = b.Health
	}
	if b.Cost != nil {
		if *b.Cost < 0 || *b.Cost > 100000 {
			return fmt.Errorf("a cost from 0 up")
		}
		d := b.Date
		if !dateRe.MatchString(d) {
			d = today()
		}
		it.Prices = append(it.Prices, MealBookPrice{Date: d, Cost: math.Round(*b.Cost*100) / 100, Store: clip(b.Store, 40)})
		if len(it.Prices) > 200 {
			it.Prices = it.Prices[len(it.Prices)-200:]
		}
	}
	return nil
}

// POST /api/pantry {name, category, qty, unit, barcode, health, cost, store}: something
// new in. Bought again (same barcode, or same name and category): it's topped up instead.
func (s *Server) handleAddMealBook(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.mealBookSetup(w, me) {
		return
	}
	if !canEditMealBook(me) {
		writeError(w, http.StatusForbidden, "ask a grown-up")
		return
	}
	var body mealBookBody
	if !readJSON(w, r, &body) {
		return
	}
	if body.Name == nil || clip(*body.Name, 80) == "" {
		writeError(w, http.StatusBadRequest, "what is it?")
		return
	}
	s.store.mu.Lock()
	var it *MealBookItem
	for _, x := range s.store.d.MealBook {
		sameCode := body.Barcode != nil && *body.Barcode != "" && x.Barcode == *body.Barcode
		sameName := strings.EqualFold(x.Name, clip(*body.Name, 80)) && (body.Category == nil || strings.EqualFold(x.Category, *body.Category))
		if sameCode || sameName {
			it = x
		}
	}
	isNew := it == nil
	if isNew {
		it = &MealBookItem{ID: plainID(), Added: today(), Prices: []MealBookPrice{}, By: me.ID, Qty: 1}
	} else if body.Qty == nil {
		q := it.Qty + 1
		body.Qty = &q
	} else {
		q := it.Qty + *body.Qty
		body.Qty = &q
	}
	if err := body.apply(it); err != nil {
		s.store.mu.Unlock()
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if isNew {
		s.store.d.MealBook = append(s.store.d.MealBook, it)
	}
	out := *it
	err := s.store.saveLocked()
	s.store.mu.Unlock()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save")
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// PUT /api/pantry/{id} (any field, and a purchase with cost); DELETE /api/pantry/{id}.
func (s *Server) handleMealBookItem(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.mealBookSetup(w, me) {
		return
	}
	if !canEditMealBook(me) {
		writeError(w, http.StatusForbidden, "ask a grown-up")
		return
	}
	var body mealBookBody
	if r.Method != http.MethodDelete && !readJSON(w, r, &body) {
		return
	}
	s.store.mu.Lock()
	i := slices.IndexFunc(s.store.d.MealBook, func(x *MealBookItem) bool { return x.ID == r.PathValue("id") })
	if i < 0 {
		s.store.mu.Unlock()
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	if r.Method == http.MethodDelete {
		s.store.d.MealBook = slices.Delete(s.store.d.MealBook, i, i+1)
		err := s.store.saveLocked()
		s.store.mu.Unlock()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "couldn't save")
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	it := s.store.d.MealBook[i]
	if err := body.apply(it); err != nil {
		s.store.mu.Unlock()
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	out := *it
	err := s.store.saveLocked()
	s.store.mu.Unlock()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save")
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// ---- Open Food Facts

var (
	offURL    = "https://world.openfoodfacts.org/api/v2/product/" // a variable so tests can point it elsewhere
	offCache  = map[string]map[string]any{}
	offMu     sync.Mutex
	offClient = &http.Client{Timeout: 12 * time.Second}
)

// GET /api/pantry/lookup?barcode=…: the product's name, brand, category guess and
// health facts, from Open Food Facts (only the barcode is sent).
func (s *Server) handleMealBookLookup(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.mealBookSetup(w, me) {
		return
	}
	code := r.URL.Query().Get("barcode")
	if !barcodeRe.MatchString(code) {
		writeError(w, http.StatusBadRequest, "a barcode is 6 to 14 digits")
		return
	}
	offMu.Lock()
	hit, ok := offCache[code]
	offMu.Unlock()
	if ok {
		writeJSON(w, http.StatusOK, hit)
		return
	}
	out, err := openFoodFacts(r.Context(), code)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	offMu.Lock()
	offCache[code] = out
	offMu.Unlock()
	writeJSON(w, http.StatusOK, out)
}

func openFoodFacts(ctx context.Context, code string) (map[string]any, error) {
	u := offURL + url.PathEscape(code) + ".json?fields=product_name,brands,nutriscore_grade,nova_group,nutriments,categories_tags,image_front_small_url"
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	req.Header.Set("User-Agent", "FamLogic/"+version+" (self-hosted family app)")
	res, err := offClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("couldn't reach Open Food Facts")
	}
	defer res.Body.Close()
	var got struct {
		Status  int `json:"status"`
		Product struct {
			Name       string         `json:"product_name"`
			Brands     string         `json:"brands"`
			NutriScore string         `json:"nutriscore_grade"`
			Nova       int            `json:"nova_group"`
			Nutriments map[string]any `json:"nutriments"`
			Categories []string       `json:"categories_tags"`
			Image      string         `json:"image_front_small_url"`
		} `json:"product"`
	}
	if err := json.NewDecoder(res.Body).Decode(&got); err != nil || got.Status != 1 {
		return nil, fmt.Errorf("Open Food Facts doesn't know that barcode")
	}
	p := got.Product
	f := func(k string) float64 {
		if v, ok := p.Nutriments[k].(float64); ok {
			return math.Round(v*10) / 10
		}
		return 0
	}
	h := MealBookHealth{NutriScore: strings.ToLower(p.NutriScore), NovaGroup: p.Nova, Kcal: f("energy-kcal_100g"), Sugar: f("sugars_100g"),
		Salt: f("salt_100g"), Fat: f("fat_100g"), Protein: f("proteins_100g"), Image: p.Image}
	if len(h.NutriScore) != 1 {
		h.NutriScore = ""
	}
	brand, _, _ := strings.Cut(p.Brands, ",")
	return map[string]any{"barcode": code, "name": p.Name, "brand": strings.TrimSpace(brand), "category": guessCategory(p.Categories), "health": h}, nil
}

func guessCategory(tags []string) string {
	all := strings.Join(tags, " ")
	switch {
	case strings.Contains(all, "frozen"):
		return "Freezer"
	case strings.Contains(all, "dairies"), strings.Contains(all, "meats"), strings.Contains(all, "fishes"), strings.Contains(all, "eggs"):
		return "Fridge"
	case strings.Contains(all, "beverages"):
		return "Drinks"
	case strings.Contains(all, "fruits"), strings.Contains(all, "vegetables"):
		return "Fruit and veg"
	case strings.Contains(all, "breads"):
		return "Bread and bakery"
	case strings.Contains(all, "snacks"), strings.Contains(all, "sweet"):
		return "Snacks"
	case all != "":
		return "Cupboard"
	}
	return "Other"
}

// ---- the end-of-day wrap-up

// GET/PUT /api/wrapup {time: "20:30" or ""}: when grown-ups get the day's wrap-up.
func (s *Server) handleWrapUp(w http.ResponseWriter, r *http.Request, me *Member) {
	if r.Method == http.MethodPut {
		if me.role() != RoleParent {
			writeError(w, http.StatusForbidden, "a parent sets this")
			return
		}
		var body struct {
			Time string `json:"time"`
		}
		if !readJSON(w, r, &body) {
			return
		}
		if body.Time != "" && !clockOnly.MatchString(body.Time) {
			writeError(w, http.StatusBadRequest, "a time like 20:30, or nothing to switch it off")
			return
		}
		s.store.mu.Lock()
		s.store.d.WrapUp = body.Time
		err := s.store.saveLocked()
		s.store.mu.Unlock()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "couldn't save")
			return
		}
	}
	s.store.mu.RLock()
	t := s.store.d.WrapUp
	s.store.mu.RUnlock()
	writeJSON(w, http.StatusOK, map[string]any{"time": t})
}

// KeepWrapUp sends each grown-up the day's wrap-up at the family's time.
func (s *Server) KeepWrapUp(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	sent := ""
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			s.store.mu.RLock()
			at := s.store.d.WrapUp
			s.store.mu.RUnlock()
			if at == "" || now.Format("15:04") != at || sent == now.Format(dayLayout) {
				continue
			}
			sent = now.Format(dayLayout)
			s.sendWrapUp(now)
		}
	}
}

// wrapUpText: the day in a sentence or two (chores done, what's still due, tomorrow's
// first events, whether tomorrow's dinner is planned).
func (s *Server) wrapUpText(now time.Time) string {
	members := s.store.Members()
	var parts []string
	if s.chores != nil && s.store.Modules().Enabled["chores"] {
		all, _ := s.chores.list(members, false)
		done, due := 0, 0
		day := now.Format(dayLayout)
		for _, c := range all {
			for _, d := range c.Done {
				if d.Date == day {
					done++
				}
			}
			if !c.Finished && c.Due != "" && c.Due <= day && !slices.ContainsFunc(c.Done, func(d ChoreDone) bool { return d.Date == day }) {
				due++
			}
		}
		parts = append(parts, fmt.Sprintf("%d %s done today", done, map[bool]string{true: "chore", false: "chores"}[done == 1]))
		if due > 0 {
			parts = append(parts, fmt.Sprintf("%d still to do", due))
		}
	}
	if s.cal != nil && s.store.Modules().Enabled["calendar"] {
		tom := now.AddDate(0, 0, 1).Format(dayLayout)
		var names []string
		people := eventPeople(members)
		for _, ev := range s.cal.all(members) {
			// (One-off family events: repeating ones aren't expanded here, and personal ones and
			// those for some people only are nobody else's.)
			if familyWide(people, withLost(ev.Who, len(ev.Lost) > 0), ev.Personal) && strings.HasPrefix(ev.Start, tom) && len(names) < 3 {
				names = append(names, ev.Title)
			}
		}
		if len(names) > 0 {
			parts = append(parts, "tomorrow: "+strings.Join(names, ", "))
		}
	}
	if s.vault != nil && s.store.Modules().Enabled["meals"] {
		tom := now.AddDate(0, 0, 1)
		planned := false
		for _, d := range s.readWeek(isoWeek(tom)) {
			if d.Date == tom.Format(dayLayout) && d.Meals["Dinner"] != "" {
				planned = true
			}
		}
		if !planned {
			parts = append(parts, "tomorrow's dinner isn't planned yet")
		}
	}
	if len(parts) == 0 {
		return ""
	}
	t := strings.Join(parts, "; ")
	return strings.ToUpper(t[:1]) + t[1:] + "."
}

func (s *Server) sendWrapUp(now time.Time) {
	text := s.wrapUpText(now)
	if text == "" {
		return
	}
	var to []string
	for _, m := range s.store.Members() {
		if m.role() == RoleParent || m.role() == RoleGrandparent {
			to = append(to, m.ID)
		}
	}
	s.store.ChoreEvents(to, Event{Type: EventWrapUp, Title: "How today went", Note: text})
}
