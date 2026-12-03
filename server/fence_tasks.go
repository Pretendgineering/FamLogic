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

// fenceTasks finds what memberID still has to do at the fence they just arrived at.
func (s *Server) fenceTasks(memberID, placeID, placeName string) {
	if s.vault == nil || placeName == "" {
		return
	}
	same := func(f string) bool {
		return f != "" && strings.EqualFold(strings.TrimSpace(f), strings.TrimSpace(placeName))
	}
	members := s.store.Members()
	var texts []string
	if s.chores != nil && s.store.Modules().Enabled["chores"] {
		if all, err := s.chores.list(members, false); err == nil {
			for _, c := range all {
				if !same(c.Fence) || c.Finished || (c.Due != "" && c.Due > today()) {
					continue
				}
				if len(c.Who) > 0 && !containsStr(c.Who, memberID) {
					continue
				}
				if fenceDue(memberID, "chore:"+c.ID) {
					texts = append(texts, c.Title)
				}
			}
		}
	}
	if s.lists != nil && s.store.Modules().Enabled["todos"] {
		for _, l := range s.lists.all(members) {
			if len(l.Who) > 0 && !containsStr(l.Who, memberID) {
				continue
			}
			for _, it := range l.Items {
				if it.Done || !same(it.Fence) || (it.Who != "" && it.Who != memberID) {
					continue
				}
				if fenceDue(memberID, "item:"+l.ID+":"+it.ID) {
					texts = append(texts, it.Text)
				}
			}
		}
	}
	for _, t := range texts {
		s.store.SendReminder(memberID, placeID, t)
	}
}

// SendReminder sends memberID a reminder now, as if from a fence reminder.
func (s *Store) SendReminder(memberID, placeID, text string) {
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
	s.addEventLocked(Event{Type: EventReminder, MemberID: m.ID, Name: m.Name, To: m.ID, Note: text, PlaceID: placeID, Place: place, Kind: "arrive"})
	s.saveLocked()
}
