package main

import (
	"net/http"
	"strings"
	"sync"
)

// Upkeep done through Chores goes in the vehicle's or thing's service history too, so the
// history shows the job whichever way it was recorded: logged on the vehicle (or thing), or
// ticked off as its upkeep chore. Homes keep no separate log: their chores' ticks are it.

// upkeepWrites: one read-and-rewrite of a vehicle's or a thing's note at a time.
var upkeepWrites sync.Mutex

// upkeepOwner: the vehicle or thing an upkeep chore's source names ("vehicle/<id>:<job>",
// "asset/<id>:<job>"), and which.
func upkeepOwner(source string) (kind, id string) {
	for _, k := range []string{"vehicle", "asset"} {
		if rest, ok := strings.CutPrefix(source, k+"/"); ok {
			if id, _, ok := strings.Cut(rest, ":"); ok && id != "" {
				return k, id
			}
		}
	}
	return "", ""
}

// upkeepJobName: the job, without the "(Vehicle name)" its chore's title ends with.
func upkeepJobName(title, owner string) string {
	return strings.TrimSpace(strings.TrimSuffix(title, " ("+owner+")"))
}

// logUpkeepDone records a ticked upkeep chore in its vehicle's or thing's history: once
// (a tick sent twice, or the same job already logged by hand that day, adds nothing).
func (s *Server) logUpkeepDone(ch Chore, date string) {
	kind, id := upkeepOwner(ch.Source)
	if kind == "" || s.vault == nil || !dateRe.MatchString(date) {
		return
	}
	upkeepWrites.Lock()
	defer upkeepWrites.Unlock()
	has := func(list []ServiceEntry, what string) bool {
		for _, e := range list {
			if e.Date == date && strings.EqualFold(e.What, what) {
				return true
			}
		}
		return false
	}
	switch kind {
	case "vehicle":
		v, ok := s.findVehicle(id)
		if !ok {
			return
		}
		what := upkeepJobName(ch.Title, v.Name)
		if what == "" || has(v.Service, what) {
			return
		}
		v.Service = append(v.Service, ServiceEntry{Date: date, What: what})
		sortService(v.Service)
		s.writeVehicle(v)
	case "asset":
		a, ok := s.findAsset(id)
		if !ok {
			return
		}
		what := upkeepJobName(ch.Title, a.Name)
		if what == "" || has(a.Service, what) {
			return
		}
		a.Service = append(a.Service, ServiceEntry{Date: date, What: what})
		sortService(a.Service)
		s.writeAsset(a)
	}
}

// unlogUpkeepDone takes back what logUpkeepDone added when the tick is taken back: the
// job's entry that day with no cost or odometer (one logged by hand with either stays).
func (s *Server) unlogUpkeepDone(ch Chore, date string) {
	kind, id := upkeepOwner(ch.Source)
	if kind == "" || s.vault == nil || date == "" {
		return
	}
	upkeepWrites.Lock()
	defer upkeepWrites.Unlock()
	drop := func(list []ServiceEntry, what string) ([]ServiceEntry, bool) {
		for i, e := range list {
			if e.Date == date && strings.EqualFold(e.What, what) && e.Cost == 0 && e.Odometer == 0 {
				return append(list[:i:i], list[i+1:]...), true
			}
		}
		return list, false
	}
	switch kind {
	case "vehicle":
		if v, ok := s.findVehicle(id); ok {
			var changed bool
			if v.Service, changed = drop(v.Service, upkeepJobName(ch.Title, v.Name)); changed {
				s.writeVehicle(v)
			}
		}
	case "asset":
		if a, ok := s.findAsset(id); ok {
			var changed bool
			if a.Service, changed = drop(a.Service, upkeepJobName(ch.Title, a.Name)); changed {
				s.writeAsset(a)
			}
		}
	}
}

func sortService(list []ServiceEntry) {
	for i := 1; i < len(list); i++ { // insertion sort: stable, and the list is short and nearly sorted
		for j := i; j > 0 && list[j].Date < list[j-1].Date; j-- {
			list[j], list[j-1] = list[j-1], list[j]
		}
	}
}

// putAwayNote removes a vehicle or thing from Maintenance without losing it: its note is marked
// archived (history kept), and the upkeep chores it kept are archived and remembered.
func (s *Server) putAwayNote(path string, reminders []Chore) error {
	n, err := readNote(path)
	if err != nil {
		return err
	}
	var ids []string
	for _, c := range reminders {
		if s.chores.archive(c.ID) == nil {
			ids = append(ids, c.ID)
		}
	}
	journalBefore(path)
	if err := noteWriteFront(n, [][2]string{{"archived", "true"}, {"put_away_chores", strings.Join(ids, ",")}}); err != nil {
		for _, id := range ids { // nothing half done: its chores carry on
			s.chores.unarchive(id)
		}
		return err
	}
	return nil
}

// bringBackNote undoes putAwayNote: the note and the chores it had are back.
func (s *Server) bringBackNote(path string) error {
	n, err := readNote(path)
	if err != nil {
		return err
	}
	ids, _ := n.field("put_away_chores")
	journalBefore(path)
	if err := noteWriteFront(n, [][2]string{{"archived", "false"}, {"put_away_chores", ""}}); err != nil {
		return err
	}
	for _, id := range strings.Split(ids, ",") {
		if id = strings.TrimSpace(id); id != "" {
			s.chores.unarchive(id)
		}
	}
	return nil
}

// POST /api/vehicles/{id}/restore: bring back a vehicle that was put away, with its reminders.
func (s *Server) handleRestoreVehicle(w http.ResponseWriter, r *http.Request, me *Member) {
	upkeepWrites.Lock()
	defer upkeepWrites.Unlock()
	if !s.vehicleLogSetup(w, me) {
		return
	}
	if !me.may("garage/edit_shared") {
		writeError(w, http.StatusForbidden, "ask a parent to bring it back")
		return
	}
	for _, v := range s.allVehicles(s.vehicleLogUnits()) {
		if v.ID == r.PathValue("id") && v.PutAway {
			if err := s.bringBackNote(v.path); err != nil {
				writeError(w, http.StatusInternalServerError, "couldn't bring it back")
				return
			}
			out, _ := s.findVehicle(v.ID)
			writeJSON(w, http.StatusOK, out)
			return
		}
	}
	writeError(w, http.StatusNotFound, "nothing put away with that id")
}
