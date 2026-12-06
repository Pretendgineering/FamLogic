package main

import (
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
