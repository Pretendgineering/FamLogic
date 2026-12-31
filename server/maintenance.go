package main

// Maintenance: everything the family looks after, in one place. Each thing is an asset:
// a property (Home care's homes, in Home/), a vehicle, RV, boat or trailer (Vehicles/),
// or anything else, such as an appliance, a computer, a server or something of the family's
// own kind (Assets/). Home care and Vehicles keep their notes, records and screens; the
// others are new notes in Assets/, written like a vehicle's: details in the front matter,
// and a Service table that is the history (date, what, cost).
//
// Upkeep that comes round again is a chore, as Home care's and Vehicles' already are, made
// once per job (its source says which asset and job), so the chores, reminders and calendar
// show it once and nothing here makes a second copy. GET /api/maintenance gathers the
// assets, what's coming up (those chores, soonest first) and what's been spent.

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

// assetKinds: the kinds of things kept in Assets/ (properties and vehicles have their own).
var assetKinds = []string{"appliance", "computer", "server", "tool", "other"}

type Asset struct {
	ID       string         `json:"id"`
	Name     string         `json:"name"`
	Kind     string         `json:"kind"`
	Make     string         `json:"make,omitempty"`
	Model    string         `json:"model,omitempty"`
	Serial   string         `json:"serial,omitempty"`
	Where    string         `json:"where,omitempty"` // a room, or which property
	Bought   string         `json:"bought,omitempty"`
	Warranty string         `json:"warranty,omitempty"` // the warranty runs to this day
	Service  []ServiceEntry `json:"service"`            // the history, oldest first
	// Worked out: the jobs that come round (chores), what was spent in the last 12 months.
	Reminders []Chore `json:"reminders"`
	Spend12   float64 `json:"spend12"`
	// Put away: removed from Maintenance, kept with its history so it can be brought back
	// (front matter archived: true, as for chores; the upkeep chores it had are in put_away_chores).
	PutAway bool `json:"putAway,omitempty"`
	path    string
}

const assetFolder = "Assets"

func cleanAssetKind(k string) string {
	k = strings.ToLower(strings.TrimSpace(k))
	if slices.Contains(assetKinds, k) {
		return k
	}
	return "other"
}

func assetSource(id string) string { return "asset/" + id + ":" }

// sourcedChores: the chores made by a rule whose source starts with prefix.
func (s *Server) sourcedChores(prefix string) []Chore {
	out := []Chore{}
	if s.chores == nil {
		return out
	}
	all, _ := s.chores.list(s.store.Members(), false)
	for _, c := range all {
		if strings.HasPrefix(c.Source, prefix) {
			out = append(out, c)
		}
	}
	return out
}

// assets: the things in Maintenance (not those put away).
func (s *Server) assets() []Asset {
	return slices.DeleteFunc(s.allAssets(), func(a Asset) bool { return a.PutAway })
}

// putAwayAssets: the things removed from Maintenance, which can be brought back.
func (s *Server) putAwayAssets() []Asset {
	return slices.DeleteFunc(s.allAssets(), func(a Asset) bool { return !a.PutAway })
}

func (s *Server) allAssets() []Asset {
	dir := filepath.Join(s.vault.dir, assetFolder)
	entries, _ := os.ReadDir(dir)
	reminders := s.sourcedChores("asset/")
	yearAgo := familyDay(time.Now()).AddDate(-1, 0, 0).Format("2006-01-02")
	out := []Asset{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		n, err := readNote(path)
		if err != nil {
			continue
		}
		front := "---\n" + strings.Join(n.front, "\n") + "\n---\n"
		id := frontValue(front, "famlogic_id")
		if !cardID.MatchString(id) {
			id = plainID()
			n.front = append(n.front, "famlogic_id: "+id)
			writeAtomic(path, []byte("---\n"+strings.Join(n.front, "\n")+"\n---\n"+n.body))
		}
		a := Asset{ID: id, Name: strings.TrimSuffix(e.Name(), ".md"), Kind: cleanAssetKind(frontValue(front, "kind")), Make: frontValue(front, "make"),
			Model: frontValue(front, "model"), Serial: frontValue(front, "serial"), Where: frontValue(front, "where"), Bought: frontValue(front, "bought"),
			Warranty: frontValue(front, "warranty"), Service: []ServiceEntry{}, Reminders: []Chore{}, PutAway: frontValue(front, "archived") == "true", path: path}
		secs := readSections(n.body, []string{serviceSection})
		for _, r := range tableRows("x\n" + secs[serviceSection]) {
			if len(r) >= 2 && dateRe.MatchString(r[0]) {
				se := ServiceEntry{Date: r[0], What: r[1]}
				if len(r) >= 3 {
					se.Cost = num(r[2])
				}
				a.Service = append(a.Service, se)
				if se.Date >= yearAgo {
					a.Spend12 += se.Cost
				}
			}
		}
		for _, c := range reminders {
			if strings.HasPrefix(c.Source, assetSource(id)) {
				a.Reminders = append(a.Reminders, c)
			}
		}
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

func (s *Server) findAsset(id string) (Asset, bool) {
	for _, a := range s.assets() {
		if a.ID == id {
			return a, true
		}
	}
	return Asset{}, false
}

// writeAsset writes an asset's note, keeping the rest of what's in it (other front matter,
// other sections, anything written by hand).
func (s *Server) writeAsset(a Asset) error {
	text := "# " + a.Name + "\n"
	front := []string{"type: asset", "famlogic_id: " + a.ID}
	fields := []string{"kind", "make", "model", "serial", "where", "bought", "warranty"}
	if a.path != "" {
		if n, err := readNote(a.path); err == nil {
			text = n.body
			front = nil
			for _, l := range n.front {
				k, _, _ := strings.Cut(l, ":")
				if !slices.Contains(fields, k) {
					front = append(front, l)
				}
			}
		}
	}
	for _, kv := range [][2]string{{"kind", a.Kind}, {"make", a.Make}, {"model", a.Model}, {"serial", a.Serial}, {"where", a.Where}, {"bought", a.Bought}, {"warranty", a.Warranty}} {
		if kv[1] != "" {
			front = append(front, kv[0]+": "+strings.ReplaceAll(kv[1], "\n", " "))
		}
	}
	svc := "| Date | What | Cost |\n|---|---|---|\n"
	for _, e := range a.Service {
		svc += fmt.Sprintf("| %s | %s | %.2f |\n", e.Date, strings.ReplaceAll(e.What, "|", "/"), e.Cost)
	}
	body := writeSections(text, map[string]string{serviceSection: svc}, []string{serviceSection})
	path := filepath.Join(s.vault.dir, assetFolder, a.Name+".md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := writeAtomic(path, []byte("---\n"+strings.Join(front, "\n")+"\n---\n"+body)); err != nil {
		return err
	}
	if a.path != "" && a.path != path {
		journalBefore(a.path)
		os.Remove(a.path)
	}
	return nil
}

// maintenanceOn: the area is on for me if either part of it, or the other assets, are.
func (s *Server) maintenanceSetup(w http.ResponseWriter, me *Member) bool {
	if s.vault == nil {
		writeError(w, http.StatusServiceUnavailable, "Maintenance needs the notes vault, which isn't available on this server")
		return false
	}
	if !s.store.Modules().Enabled["maintenance"] || me.level("maintenance") == LevelOff || me.Display {
		writeError(w, http.StatusForbidden, "Maintenance isn't switched on for you")
		return false
	}
	return true
}

// canEditAssets: the same people who change Home care (parents and the admin).
func canEditAssets(me *Member) bool { return canEditHome(me) }

// An upcoming job: a chore some asset keeps.
type upkeepJob struct {
	Chore
	Asset     string `json:"asset"`     // the asset's name
	AssetKind string `json:"assetKind"` // property, vehicle or one of assetKinds
	AssetID   string `json:"assetId"`
	Overdue   bool   `json:"overdue,omitempty"`
}

// GET /api/maintenance: every asset (properties, vehicles, the rest), what's coming up across
// them (soonest first), and the last 12 months' spending.
func (s *Server) handleMaintenance(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.maintenanceSetup(w, me) {
		return
	}
	on := s.store.Modules().Enabled
	td := today()
	yearAgo := familyDay(time.Now()).AddDate(-1, 0, 0).Format("2006-01-02")
	type assetRow struct {
		ID      string  `json:"id"`
		Name    string  `json:"name"`
		Kind    string  `json:"kind"`
		Area    string  `json:"area"` // home, vehicles or assets: where it's kept and changed
		Next    string  `json:"next,omitempty"`
		Spend12 float64 `json:"spend12,omitempty"`
	}
	rows := []assetRow{}
	upcoming := []upkeepJob{}
	add := func(c Chore, name, kind, id string) {
		if c.Finished || c.Due == "" {
			return
		}
		upcoming = append(upcoming, upkeepJob{Chore: c, Asset: name, AssetKind: kind, AssetID: id, Overdue: c.Due < td})
	}
	next := func(cs []Chore) string {
		n := ""
		for _, c := range cs {
			if !c.Finished && c.Due != "" && (n == "" || c.Due < n) {
				n = c.Due
			}
		}
		return n
	}
	spend := map[string]float64{}
	if on["homestead"] && me.level("homestead") != LevelOff {
		for _, p := range s.homeProperties() {
			id := p["id"]
			jobs := s.sourcedChores(homeSource(id))
			for _, c := range jobs {
				add(c, p["name"], "property", id)
			}
			rows = append(rows, assetRow{ID: id, Name: p["name"], Kind: "property", Area: "home", Next: next(jobs)})
		}
	}
	if on["garage"] && me.level("garage") != LevelOff {
		for _, v := range s.vehicles(s.vehicleLogUnits()) {
			for _, c := range v.Reminders {
				add(c, v.Name, v.Kind, v.ID)
			}
			sum := 0.0
			for _, e := range v.Service {
				if e.Date >= yearAgo {
					sum += e.Cost
				}
			}
			for _, f := range v.Fuel {
				if f.Date >= yearAgo {
					spend["fuel"] += f.Cost
				}
			}
			spend["vehicles"] += sum
			rows = append(rows, assetRow{ID: v.ID, Name: v.Name, Kind: v.Kind, Area: "vehicles", Next: next(v.Reminders), Spend12: sum})
		}
	}
	for _, a := range s.assets() {
		for _, c := range a.Reminders {
			add(c, a.Name, a.Kind, a.ID)
		}
		spend["assets"] += a.Spend12
		rows = append(rows, assetRow{ID: a.ID, Name: a.Name, Kind: a.Kind, Area: "assets", Next: next(a.Reminders), Spend12: a.Spend12})
	}
	sort.SliceStable(upcoming, func(i, j int) bool { return upcoming[i].Due < upcoming[j].Due })
	writeJSON(w, http.StatusOK, map[string]any{"assets": rows, "upcoming": upcoming, "spend12": spend, "kinds": assetKinds,
		"canEdit": canEditAssets(me), "parts": map[string]bool{"home": on["homestead"] && me.level("homestead") != LevelOff, "vehicles": on["garage"] && me.level("garage") != LevelOff}})
}

// GET /api/assets: the other assets, in full.
func (s *Server) handleAssets(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.maintenanceSetup(w, me) {
		return
	}
	if r.URL.Query().Get("putAway") == "1" {
		writeJSON(w, http.StatusOK, map[string]any{"assets": s.putAwayAssets(), "kinds": assetKinds, "canEdit": canEditAssets(me)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"assets": s.assets(), "kinds": assetKinds, "canEdit": canEditAssets(me)})
}

// POST /api/assets/{id}/restore: bring back a thing that was put away, with the upkeep
// chores it had (by whoever may change Maintenance).
func (s *Server) handleRestoreAsset(w http.ResponseWriter, r *http.Request, me *Member) {
	upkeepWrites.Lock()
	defer upkeepWrites.Unlock()
	if !s.maintenanceSetup(w, me) {
		return
	}
	if !canEditAssets(me) {
		writeError(w, http.StatusForbidden, "ask a parent to bring it back")
		return
	}
	i := slices.IndexFunc(s.putAwayAssets(), func(a Asset) bool { return a.ID == r.PathValue("id") })
	if i < 0 {
		writeError(w, http.StatusNotFound, "nothing put away with that id")
		return
	}
	if err := s.bringBackNote(s.putAwayAssets()[i].path); err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't bring it back")
		return
	}
	out, _ := s.findAsset(r.PathValue("id"))
	writeJSON(w, http.StatusOK, out)
}

type assetBody struct {
	Name, Kind, Make, Model, Serial, Where, Bought, Warranty *string
}

func (b assetBody) apply(a *Asset) string {
	set := func(p *string, to *string, max int) {
		if p != nil {
			*to = strings.TrimSpace(strings.ReplaceAll(*p, "\n", " "))
			if len([]rune(*to)) > max {
				*to = string([]rune(*to)[:max])
			}
		}
	}
	set(b.Name, &a.Name, 60)
	set(b.Make, &a.Make, 60)
	set(b.Model, &a.Model, 60)
	set(b.Serial, &a.Serial, 80)
	set(b.Where, &a.Where, 60)
	set(b.Bought, &a.Bought, 10)
	set(b.Warranty, &a.Warranty, 10)
	if b.Kind != nil {
		a.Kind = cleanAssetKind(*b.Kind)
	}
	a.Name = cleanCardName(a.Name)
	switch {
	case a.Name == "":
		return "give it a name"
	case a.Bought != "" && !dateRe.MatchString(a.Bought), a.Warranty != "" && !dateRe.MatchString(a.Warranty):
		return "dates are YYYY-MM-DD"
	}
	return ""
}

// assetNameTaken: another thing has that name (one put away too: its note keeps the name).
func (s *Server) assetNameTaken(name, except string) bool {
	for _, a := range s.allAssets() {
		if strings.EqualFold(a.Name, name) && a.ID != except {
			return true
		}
	}
	return false
}

// POST /api/assets {name, kind, make, model, serial, where, bought, warranty}
func (s *Server) handleAddAsset(w http.ResponseWriter, r *http.Request, me *Member) {
	upkeepWrites.Lock() // one change at a time to a vehicle's or thing's note: none lost
	defer upkeepWrites.Unlock()
	if !s.maintenanceSetup(w, me) {
		return
	}
	if !canEditAssets(me) {
		writeError(w, http.StatusForbidden, "ask a parent to add it")
		return
	}
	var body assetBody
	if !readJSON(w, r, &body) {
		return
	}
	a := Asset{ID: plainID(), Kind: "other"}
	if why := body.apply(&a); why != "" {
		writeError(w, http.StatusBadRequest, why)
		return
	}
	if s.assetNameTaken(a.Name, "") {
		writeError(w, http.StatusConflict, "there's one called that already")
		return
	}
	if err := s.writeAsset(a); err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save it")
		return
	}
	out, _ := s.findAsset(a.ID)
	writeJSON(w, http.StatusOK, out)
}

// PUT /api/assets/{id} (the fields to change); DELETE /api/assets/{id} (put away: kept, with
// its history, and its upkeep chores archived; POST /api/assets/{id}/restore brings it back).
func (s *Server) handleAsset(w http.ResponseWriter, r *http.Request, me *Member) {
	upkeepWrites.Lock() // one change at a time to a vehicle's or thing's note: none lost
	defer upkeepWrites.Unlock()
	if !s.maintenanceSetup(w, me) {
		return
	}
	if !canEditAssets(me) {
		writeError(w, http.StatusForbidden, "ask a parent to change it")
		return
	}
	a, ok := s.findAsset(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "no such thing")
		return
	}
	if r.Method == http.MethodDelete {
		// Put away, not deleted: the note stays (with its history), and its upkeep chores
		// stop; POST …/restore brings both back.
		if err := s.putAwayNote(a.path, a.Reminders); err != nil {
			writeError(w, http.StatusInternalServerError, "couldn't remove it")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "putAway": true})
		return
	}
	var body assetBody
	if !readJSON(w, r, &body) {
		return
	}
	if why := body.apply(&a); why != "" {
		writeError(w, http.StatusBadRequest, why)
		return
	}
	if s.assetNameTaken(a.Name, a.ID) {
		writeError(w, http.StatusConflict, "there's one called that already")
		return
	}
	if err := s.writeAsset(a); err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save it")
		return
	}
	out, _ := s.findAsset(a.ID)
	writeJSON(w, http.StatusOK, out)
}

// POST /api/assets/{id}/service {date, what, cost, every}: log work done; with every, the job
// comes round again as a chore for the asset (one per job: logging it again moves it on).
func (s *Server) handleAssetService(w http.ResponseWriter, r *http.Request, me *Member) {
	upkeepWrites.Lock() // one change at a time to a vehicle's or thing's note: none lost
	defer upkeepWrites.Unlock()
	if !s.maintenanceSetup(w, me) {
		return
	}
	if !canEditAssets(me) {
		writeError(w, http.StatusForbidden, "ask a parent to log it")
		return
	}
	a, ok := s.findAsset(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "no such thing")
		return
	}
	var body struct {
		Date  string  `json:"date"`
		What  string  `json:"what"`
		Cost  float64 `json:"cost"`
		Every string  `json:"every"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.Date == "" {
		body.Date = today()
	}
	body.What = strings.TrimSpace(strings.ReplaceAll(body.What, "\n", " "))
	if !dateRe.MatchString(body.Date) || body.What == "" || len([]rune(body.What)) > 80 || !validEvery(body.Every) || body.Cost < 0 || body.Cost > 1e7 {
		writeError(w, http.StatusBadRequest, "say what was done (and how often it repeats, if it does)")
		return
	}
	a.Service = append(a.Service, ServiceEntry{Date: body.Date, What: body.What, Cost: body.Cost})
	sort.SliceStable(a.Service, func(i, j int) bool { return a.Service[i].Date < a.Service[j].Date })
	if err := s.writeAsset(a); err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save it")
		return
	}
	s.keepUpkeep(assetSource(a.ID)+homeSlug(body.What), body.What+" ("+a.Name+")", a.Name, body.Every, body.Date, a.Reminders)
	out, _ := s.findAsset(a.ID)
	writeJSON(w, http.StatusOK, out)
}

// keepUpkeep makes (or moves on) the one chore for a job that comes round: never a second one
// for the same source. While Chores is off it waits (module_waiting.go).
func (s *Server) keepUpkeep(src, title, forName, every, from string, have []Chore) {
	if every == "" || s.chores == nil {
		return
	}
	if !s.store.ModuleOn("chores") {
		_ = s.store.addJobWaiting(JobWaiting{Source: src, Title: title, For: forName, Every: every, From: from})
		return
	}
	due := nextDue(every, from)
	members := s.store.Members()
	if i := slices.IndexFunc(have, func(c Chore) bool { return c.Source == src }); i >= 0 {
		s.chores.update(have[i].ID, ChoreInput{Every: &every, Due: &due}, members)
		return
	}
	// Another look, in case the asset's list was read before someone else just made it.
	for _, c := range s.sourcedChores(src) {
		if c.Source == src {
			s.chores.update(c.ID, ChoreInput{Every: &every, Due: &due}, members)
			return
		}
	}
	s.chores.create(ChoreInput{Title: &title, Every: &every, Due: &due, Source: &src, For: &forName, Who: &[]string{}}, members)
}

// DELETE /api/assets/{id}/service/{i}: take back an entry (by its place in the history).
func (s *Server) handleDeleteAssetService(w http.ResponseWriter, r *http.Request, me *Member) {
	upkeepWrites.Lock() // one change at a time to a vehicle's or thing's note: none lost
	defer upkeepWrites.Unlock()
	if !s.maintenanceSetup(w, me) {
		return
	}
	if !canEditAssets(me) {
		writeError(w, http.StatusForbidden, "ask a parent")
		return
	}
	a, ok := s.findAsset(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "no such thing")
		return
	}
	var i int
	if _, err := fmt.Sscan(r.PathValue("i"), &i); err != nil || i < 0 || i >= len(a.Service) {
		writeError(w, http.StatusNotFound, "no such entry")
		return
	}
	a.Service = append(a.Service[:i], a.Service[i+1:]...)
	if err := s.writeAsset(a); err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save it")
		return
	}
	out, _ := s.findAsset(a.ID)
	writeJSON(w, http.StatusOK, out)
}
