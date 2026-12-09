package main

// Steward's conversations start fresh. While someone has Steward open (on any of their
// devices) the model sees the conversation so far; once they close it, it's kept for five
// minutes, so reopening it straight away carries on where it was. After that the next thing
// they say starts a new conversation: the model sees none of the old one. A conversation
// nobody has touched for half an hour ends too (for apps that never say they closed it).
//
// This only decides what the model is sent. The saved conversation (the last 40 messages)
// isn't deleted when one ends; "Start over" still clears it. Undo is kept as it was.

import (
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	stewardGrace = 5 * time.Minute  // a closed conversation can be reopened this long
	stewardIdle  = 30 * time.Minute // with no word from any device, it ends anyway
)

// stewardNow is the clock conversations go by (tests move it on).
var stewardNow = time.Now

type stewardSession struct {
	start    int64                // messages from this time (ms) on are the conversation
	open     map[string]time.Time // devices that have it open, and when each was last heard from
	closedAt time.Time            // when the last open device closed it
	active   time.Time            // the last time anyone opened it or said something
}

type stewardSessions struct {
	mu sync.Mutex
	by map[string]*stewardSession // person id
}

// now: the person's conversation as of now, starting a new one if the old one has ended.
// Call with mu held.
func (ss *stewardSessions) now(id string, now time.Time) *stewardSession {
	if ss.by == nil {
		ss.by = map[string]*stewardSession{}
	}
	c := ss.by[id]
	// Unknown (a new person, or the server restarted): a new conversation, never the old one.
	if c == nil {
		c = &stewardSession{start: now.UnixMilli(), open: map[string]time.Time{}, active: now}
		ss.by[id] = c
		return c
	}
	for dev, seen := range c.open {
		if now.Sub(seen) > stewardIdle { // a device that went quiet without closing it
			delete(c.open, dev)
			if seen.After(c.closedAt) {
				c.closedAt = seen
			}
		}
	}
	ended := len(c.open) == 0 && !c.closedAt.IsZero() && now.Sub(c.closedAt) > stewardGrace
	if now.Sub(c.active) > stewardIdle {
		ended = true
	}
	if ended {
		*c = stewardSession{start: now.UnixMilli(), open: map[string]time.Time{}, active: now}
	}
	return c
}

// opened: a device shows the conversation. Within the grace period it's the same one.
func (ss *stewardSessions) opened(id, dev string, now time.Time) int64 {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	c := ss.now(id, now)
	c.open[dev] = now
	c.closedAt, c.active = time.Time{}, now
	return c.start
}

// closed: a device stopped showing it. Once no device has it open, the grace period starts.
func (ss *stewardSessions) closed(id, dev string, now time.Time) {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	c := ss.now(id, now)
	if _, ok := c.open[dev]; !ok && len(c.open) > 0 {
		return
	}
	delete(c.open, dev)
	if len(c.open) == 0 {
		c.closedAt = now
	}
}

// said: someone said something (from any device): it's the conversation's start time.
func (ss *stewardSessions) said(id string, now time.Time) int64 {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	c := ss.now(id, now)
	c.active = now
	return c.start
}

// restart: "Start over": a new conversation now, with whoever has it open still open.
func (ss *stewardSessions) restart(id string, now time.Time) {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	c := ss.now(id, now)
	c.start, c.active = now.UnixMilli(), now
}

// since: the messages of the conversation that started at start.
func since(msgs []AssistantMsg, start int64) []AssistantMsg {
	out := []AssistantMsg{}
	for _, m := range msgs {
		if m.Time >= start {
			out = append(out, m)
		}
	}
	return out
}

// stewardDevice: which of the person's devices is asking ("client" in the query or body),
// so closing Steward on one doesn't end it on another that still has it open.
func stewardDevice(r *http.Request, given string) string {
	d := strings.TrimSpace(given)
	if d == "" {
		d = r.URL.Query().Get("client")
	}
	if d == "" {
		d = "default"
	}
	if len(d) > 64 {
		d = d[:64]
	}
	return d
}

// POST /api/steward/close {client?}: this device closed Steward.
func (s *Server) handleAssistantClose(w http.ResponseWriter, r *http.Request, me *Member) {
	var body struct {
		Client string `json:"client"`
	}
	if r.ContentLength > 0 && !readJSON(w, r, &body) {
		return
	}
	s.sessions.closed(me.ID, stewardDevice(r, body.Client), stewardNow())
	w.WriteHeader(http.StatusNoContent)
}
