package main

// Chores and to-dos tied to a fence: arriving there while one is still to do
// sends the person a reminder ("Pick up the dry cleaning", at the shops). The
// fence is kept by name: "fence:" in a chore's note, "📍 Name" on a to-do line.
// A reminder goes again on a later visit if it's still not done, but not twice
// within half an hour.

import (
	"strings"
	"sync"
	"time"
)

var fenceSent = struct {
	sync.Mutex
	at map[string]int64 // member|thing -> unix ms
}{at: map[string]int64{}}

func fenceDue(memberID, key string) bool {
	fenceSent.Lock()
	defer fenceSent.Unlock()
	k := memberID + "|" + key
	now := time.Now().UnixMilli()
	if now-fenceSent.at[k] < 30*60_000 {
		return false
	}
	fenceSent.at[k] = now
	return true
}

// fenceTasks finds what memberID still has to do at the fence they just came into, or (for a
// to-do marked 🚪) just left. It goes off at once (see Presence.Near), not after the wait the
// family's arrival announcements have.
func (s *Server) fenceTasks(memberID, placeID, placeName string, leaving bool) {
	s.routinePlace(memberID, placeName, leaving) // routines that start on arriving, or end on leaving
	if leaving {
		s.choresLeave(memberID, placeName) // chores that end on leaving
	}
	if !leaving {
		s.listsArrive(memberID, placeName)  // lists that start on arriving (first, so their items can remind there)
		s.choresArrive(memberID, placeName) // chores that start on arriving
	}
	s.itemsPlace(memberID, placeName, leaving) // to-dos that start on arriving or end on leaving, lists that end on leaving
	if s.vault == nil || placeName == "" {
		return
	}
	same := func(f string) bool {
		return f != "" && strings.EqualFold(strings.TrimSpace(f), strings.TrimSpace(placeName))
	}
	members := s.store.Members()
	type due struct{ text, ref string }
	var tasks []due
	if s.chores != nil && s.store.Modules().Enabled["chores"] && !leaving {
		if all, err := s.chores.list(members, false); err == nil {
			for _, c := range all {
				if !same(c.Fence) || c.Finished || c.NotYet || (c.Due != "" && c.Due > today()) {
					continue
				}
				if !c.forAnyone() && !containsStr(c.Who, memberID) {
					continue
				}
				if ref := "chore:" + c.ID; fenceDue(memberID, ref) {
					tasks = append(tasks, due{c.Title, ref})
				}
			}
		}
	}
	if s.lists != nil && s.store.Modules().Enabled["todos"] {
		for _, l := range s.lists.all(members) {
			if !l.forAnyone() && !containsStr(l.Who, memberID) {
				continue
			}
			for _, it := range l.Items {
				if it.Done || it.NotYet || !same(it.Fence) || it.FenceLeave != leaving || (it.Who != "" && it.Who != memberID) {
					continue
				}
				if ref := "item:" + l.ID + ":" + it.ID; fenceDue(memberID, ref) {
					tasks = append(tasks, due{it.Text, ref})
				}
			}
		}
	}
	for _, t := range tasks {
		s.store.SendReminder(memberID, placeID, t.text, t.ref, leaving)
	}
}

// SendReminder sends memberID a reminder now, as if from a fence reminder. ref is the chore or
// to-do it's about (Event.Ref).
func (s *Store) SendReminder(memberID, placeID, text, ref string, leaving bool) {
	text, ok := cleanReminderText(text)
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.d.Members[memberID]
	if !ok {
		return
	}
	place := ""
	if p, ok := s.d.Places[placeID]; ok {
		place = p.Name
	}
	s.addEventLocked(Event{Type: EventReminder, MemberID: m.ID, Name: m.Name, To: m.ID, Note: text, PlaceID: placeID, Place: place, Kind: map[bool]string{false: "arrive", true: "leave"}[leaving], Ref: ref})
	s.saveLocked()
}
