package main

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
)

// Message bursts. When one chat sends someone lots of messages quickly (often a child),
// the first few alert as usual and then the chat goes quiet for that person: messages
// still arrive and show in the chat, they just don't each set off a notification.
// After a while, one summary alert says how many came in, unless they've been read.
//
//   - A burst is per person and per chat: burstAlerts alerts within burstWindow.
//   - The next message starts a cool-down of burstCoolDown. Messages during it are held for
//     the summary (whoever in the chat sent them).
//   - When the cool-down ends, one summary goes out for the held messages that person
//     hasn't read yet; none if they've read them all. Then alerts start afresh.
//   - Reading the chat ends a cool-down early (they're looking at it); held messages they
//     haven't read yet are still summed up when it would have ended.
//   - Only chat alerts are affected. SOS and every other alert are never held.
//
// This is kept in memory: a restart forgets a pending summary, never a message.
const (
	burstAlerts   = 3
	burstWindow   = 2 * time.Minute
	burstCoolDown = 10 * time.Minute
)

type burstKey struct{ to, conv string }

type heldChat struct {
	id         int64
	from, name string
}

type burstState struct {
	alerts    []time.Time // alerts sent within burstWindow
	quietTill time.Time   // a cool-down runs until then (zero: none)
	summaryAt time.Time   // when held messages are summed up (zero: nothing held)
	title     string      // the chat's title for this person ("" for one-to-one)
	held      []heldChat
}

type chatBursts struct {
	mu sync.Mutex
	m  map[burstKey]*burstState
}

// let says whether `to` should be alerted now about message id in conv; if not, the message
// is held for the summary.
func (b *chatBursts) let(now time.Time, to, conv, title string, id int64, from, name string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.m == nil {
		b.m = map[burstKey]*burstState{}
	}
	k := burstKey{to, conv}
	st := b.m[k]
	if st == nil {
		st = &burstState{}
		b.m[k] = st
	}
	st.title = title
	if now.Before(st.quietTill) {
		st.held = append(st.held, heldChat{id, from, name})
		return false
	}
	st.alerts = slices.DeleteFunc(st.alerts, func(t time.Time) bool { return now.Sub(t) >= burstWindow })
	if len(st.alerts) < burstAlerts {
		st.alerts = append(st.alerts, now)
		return true
	}
	st.quietTill = now.Add(burstCoolDown)
	if st.summaryAt.IsZero() {
		st.summaryAt = st.quietTill
	}
	st.held = append(st.held, heldChat{id, from, name})
	return false
}

// read notes that `to` has read conv up to message upTo.
func (b *chatBursts) read(to, conv string, upTo int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	st := b.m[burstKey{to, conv}]
	if st == nil {
		return
	}
	st.alerts, st.quietTill = nil, time.Time{}
	st.held = slices.DeleteFunc(st.held, func(h heldChat) bool { return h.id <= upTo })
	if len(st.held) == 0 {
		delete(b.m, burstKey{to, conv})
	}
}

type burstDue struct {
	to, conv, title string
	held            []heldChat
}

// due hands over the summaries whose time has come (each once) and ends their cool-downs.
func (b *chatBursts) due(now time.Time) []burstDue {
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []burstDue
	for k, st := range b.m {
		if st.summaryAt.IsZero() || now.Before(st.summaryAt) {
			if st.summaryAt.IsZero() && !now.Before(st.quietTill) && len(st.alerts) == 0 {
				delete(b.m, k) // nothing left to remember
			}
			continue
		}
		if len(st.held) > 0 {
			out = append(out, burstDue{k.to, k.conv, st.title, st.held})
		}
		delete(b.m, k)
	}
	return out
}

// summaryText is what the summary alert says: who wrote and how many messages.
func summaryText(held []heldChat) (names, note string) {
	var who []string
	for _, h := range held {
		if !slices.Contains(who, h.name) {
			who = append(who, h.name)
		}
	}
	switch len(who) {
	case 1:
		names = who[0]
	case 2:
		names = who[0] + " and " + who[1]
	default:
		names = strings.Join(who[:len(who)-1], ", ") + " and " + who[len(who)-1]
	}
	if len(held) == 1 {
		return names, "1 more message"
	}
	return names, fmt.Sprintf("%d more messages", len(held))
}

// sendChatSummaries sends the summaries that are due, leaving out messages already read.
func (s *Server) sendChatSummaries(now time.Time) {
	if s.chat == nil {
		return
	}
	for _, d := range s.bursts.due(now) {
		reads, _ := s.chat.Reads(d.conv)
		unread := slices.DeleteFunc(d.held, func(h heldChat) bool { return h.id <= reads[d.to] })
		if len(unread) == 0 {
			continue
		}
		names, note := summaryText(unread)
		last := unread[len(unread)-1]
		s.store.chatSummaryEvent(d.to, last.from, names, d.conv, d.title, note, last.id)
	}
}

// chatSummaryJob sends message-burst summaries when they're due. While Chat is off they're let go,
// so switching it on again doesn't send old ones.
func (s *Server) chatSummaryJob() Job {
	return Job{Name: "chat summaries", Module: "chat", Every: 30 * time.Second,
		Run: func(_ context.Context, now time.Time) { s.sendChatSummaries(now) },
		Off: func(now time.Time) { s.bursts.due(now) }}
}
