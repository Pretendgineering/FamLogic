package main

import (
	"slices"
	"strings"
	"time"
)

// Home care, Vehicles and Maintenance keep their upkeep as chores and calendar events, which are
// other modules' things. While Chores or Calendar is off nothing is written there: what's owed is
// remembered here, and made when that module is on again.

// UpkeepWaiting is what's owed. Only times the family gave are kept; the rest is in their notes.
type UpkeepWaiting struct {
	Homes map[string]HomeWaiting `json:"homes,omitempty"` // by property
	Jobs  []JobWaiting           `json:"jobs,omitempty"`  // a vehicle's or thing's repeating jobs, one per source
}

// HomeWaiting: a property saved while Chores or Calendar was off, with the dates given for its
// chores, by job key (see syncHome).
type HomeWaiting struct {
	LastDone map[string]string `json:"lastDone,omitempty"`
	StartOn  map[string]string `json:"startOn,omitempty"`
}

type JobWaiting struct {
	Source string `json:"source"`
	Title  string `json:"title"`
	For    string `json:"for"`
	Every  string `json:"every"`
	From   string `json:"from"` // when it was last done
}

// setHomeWaiting remembers a property to bring up to date later (nil: it's up to date).
func (s *Store) setHomeWaiting(id string, w *HomeWaiting) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, had := s.d.Waiting.Homes[id]; !had && w == nil {
		return nil
	}
	if w == nil {
		delete(s.d.Waiting.Homes, id)
		return s.saveLocked()
	}
	if s.d.Waiting.Homes == nil {
		s.d.Waiting.Homes = map[string]HomeWaiting{}
	}
	s.d.Waiting.Homes[id] = *w
	return s.saveLocked()
}

func (s *Store) homeWaiting(id string) HomeWaiting {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.d.Waiting.Homes[id]
}

func (s *Store) homesWaiting() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ids := []string{}
	for id := range s.d.Waiting.Homes {
		ids = append(ids, id)
	}
	return ids
}

// addJobWaiting remembers a repeating job; logged again, the newer one counts.
func (s *Store) addJobWaiting(j JobWaiting) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.d.Waiting.Jobs = append(slices.DeleteFunc(slices.Clone(s.d.Waiting.Jobs), func(x JobWaiting) bool { return x.Source == j.Source }), j)
	return s.saveLocked()
}

// takeJobsWaiting hands over the jobs owed and forgets them.
func (s *Store) takeJobsWaiting() []JobWaiting {
	s.mu.Lock()
	defer s.mu.Unlock()
	jobs := s.d.Waiting.Jobs
	if len(jobs) == 0 {
		return nil
	}
	s.d.Waiting.Jobs = nil
	_ = s.saveLocked()
	return jobs
}

// modulesBack makes what was owed to the modules that are on now.
func (s *Server) modulesBack() {
	on := s.store.Modules().Enabled
	if on["homestead"] && (on["chores"] || on["calendar"]) {
		paths := s.homePaths()
		for _, id := range s.store.homesWaiting() {
			p := HomeProfile{ID: id} // removed since: whatever chores it had go
			if _, ok := paths[id]; ok || id == mainHome {
				p = s.readHomeID(id)
			}
			_ = s.syncHome(p, nil, nil) // still owed if it fails
		}
	}
	if !on["chores"] {
		return
	}
	upkeepWrites.Lock()
	defer upkeepWrites.Unlock()
	for _, j := range s.store.takeJobsWaiting() {
		if s.stillKept(j.Source) {
			s.keepUpkeep(j.Source, j.Title, j.For, j.Every, j.From, nil)
		}
	}
}

// stillKept: the vehicle or thing a job is for hasn't been removed or put away.
func (s *Server) stillKept(source string) bool {
	owner, _, _ := strings.Cut(source, ":")
	kind, id, _ := strings.Cut(owner, "/")
	if kind == "vehicle" {
		_, ok := s.findVehicle(id)
		return ok
	}
	return slices.ContainsFunc(s.assets(), func(a Asset) bool { return a.ID == id })
}

// setModules switches modules for the family, and brings back up to date what comes on: chores
// carry on from today (the days off aren't missed), and upkeep owed is made.
func (s *Server) setModules(enabled map[string]bool, setupDone bool) error {
	wasOn := s.store.ModuleOn("chores")
	if err := s.store.SetModules(enabled, setupDone); err != nil {
		return err
	}
	if !wasOn && s.store.ModuleOn("chores") && s.chores != nil {
		s.skipChoreDays(time.Now())
	}
	s.modulesBack()
	return nil
}
