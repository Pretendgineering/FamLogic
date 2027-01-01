package main

// The end of a family meeting. Through it the family stages outcomes: jobs handed out, stars for
// work done well, votes. At the end one "Apply changes & end meeting" sends what's settled to
// where it belongs, once: jobs onto the "From family meetings" to-dos, stars onto each person's
// stars, and a vote's winner kept as the slide's decision. What the person ending it may not do
// is given there and then, from the TV too (children run meetings as well): each is in the feed,
// and a parent can take stars back afterwards. Applying again only applies what's still waiting.

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// MeetingStar: stars for someone, for something done well; Given once on their stars.
type MeetingStar struct {
	Who   string `json:"who"`
	Stars int    `json:"stars"`
	For   string `json:"for,omitempty"`
	Given bool   `json:"given,omitempty"`
}

var meetingStarRe = regexp.MustCompile(`^\+ ⭐(\d+) @(\S+)(?: (.*?))?( ✓)?$`)

const decidedPrefix = "Decided: "

// MeetingPending: what applying would do now.
type MeetingPending struct {
	Jobs  []pendingJob  `json:"jobs"`
	Stars []pendingStar `json:"stars"`
	Votes []pendingVote `json:"votes"`
	// Jobs nobody has taken (they stay on the slide, not sent).
	Unassigned int `json:"unassigned"`
}
type pendingJob struct {
	Slide string `json:"slide"`
	Text  string `json:"text"`
	Who   string `json:"who"`
}
type pendingStar struct {
	Slide string `json:"slide"`
	Who   string `json:"who"`
	Stars int    `json:"stars"`
	For   string `json:"for,omitempty"`
}
type pendingVote struct {
	Slide  string   `json:"slide"`
	Winner string   `json:"winner,omitempty"`
	Tied   []string `json:"tied,omitempty"` // no single winner: nothing is decided
}

func decided(sl MeetingSlide) bool {
	for _, n := range sl.Notes {
		if strings.HasPrefix(n, decidedPrefix) {
			return true
		}
	}
	return false
}

// voteResult: the choice with the most votes, or the ones tied at the top (none voted: nil, nil).
func voteResult(sl MeetingSlide) (string, []string) {
	best, top := 0, []string{}
	for _, o := range sl.Options {
		switch n := len(o.Votes); {
		case n > best:
			best, top = n, []string{o.Text}
		case n == best && n > 0:
			top = append(top, o.Text)
		}
	}
	if best == 0 {
		return "", nil
	}
	if len(top) == 1 {
		return top[0], nil
	}
	return "", top
}

func meetingPending(m Meeting) MeetingPending {
	p := MeetingPending{Jobs: []pendingJob{}, Stars: []pendingStar{}, Votes: []pendingVote{}}
	for _, sl := range m.Slides {
		for _, j := range sl.Jobs {
			switch {
			case j.Sent:
			case j.Who == "":
				p.Unassigned++
			default:
				p.Jobs = append(p.Jobs, pendingJob{sl.Title, j.Text, j.Who})
			}
		}
		for _, st := range sl.Stars {
			if !st.Given {
				p.Stars = append(p.Stars, pendingStar{sl.Title, st.Who, st.Stars, st.For})
			}
		}
		if len(sl.Options) > 0 && !decided(sl) {
			if win, tied := voteResult(sl); win != "" || tied != nil {
				p.Votes = append(p.Votes, pendingVote{sl.Title, win, tied})
			}
		}
	}
	return p
}

// sendMeetingJobs puts the meeting's assigned, unsent jobs onto the "From family meetings"
// to-dos, marking each sent. Returns how many went (none while Checklists is off: they wait).
func (s *Server) sendMeetingJobs(m *Meeting, members []Member) (int, error) {
	if s.lists == nil || !s.store.ModuleOn("todos") {
		return 0, nil
	}
	var listID string
	for _, l := range s.lists.all(members) {
		if l.Kind == "todos" && l.Title == "From family meetings" {
			listID = l.ID
		}
	}
	sent := 0
	for i := range m.Slides {
		for k := range m.Slides[i].Jobs {
			j := &m.Slides[i].Jobs[k]
			if j.Sent || j.Who == "" {
				continue
			}
			if listID == "" {
				l, err := s.lists.create("From family meetings", "todos", nil, members)
				if err != nil {
					return sent, err
				}
				listID = l.ID
			}
			if _, err := s.lists.addItem(listID, j.Text, j.Who, "", "", members); err != nil {
				return sent, err
			}
			j.Sent = true
			sent++
		}
	}
	if sent > 0 {
		taskChanges.ring()
	}
	return sent, nil
}

// POST /api/meetings/{id}/slides/{slide}/stars {who, stars, for}: stars for someone, given at the
// end. Whoever runs the meeting (a parent, or the TV) stages them; stars 0 takes back ones not
// given yet. Stars already given are taken back by a parent only (stars 0, or a new number: the
// difference comes off the person's stars), and that's in the feed too.
func (s *Server) handleMeetingStars(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.meetingsOn(w, me) {
		return
	}
	if !me.may("meetings/run") {
		writeError(w, http.StatusForbidden, "whoever runs the meeting gives the stars")
		return
	}
	var body struct {
		Who   string `json:"who"`
		Stars int    `json:"stars"`
		For   string `json:"for"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	members := s.store.Members()
	who := resolveWho(members, body.Who)
	if who == "" {
		writeError(w, http.StatusBadRequest, "who are they for?")
		return
	}
	if p, ok := s.store.MemberByID(who); ok && p.Display {
		writeError(w, http.StatusBadRequest, "a display is a screen, not a person: it doesn't earn stars")
		return
	}
	if body.Stars < 0 || body.Stars > 20 {
		writeError(w, http.StatusBadRequest, "0 to 20 stars")
		return
	}
	why := strings.TrimSpace(strings.NewReplacer("\n", " ", " ✓", "").Replace(body.For))
	var takenBack []MeetingStar
	m, err := s.meetings.change(r.PathValue("id"), members, func(m *Meeting) error {
		sl, err := slideAt(m, r)
		if err != nil {
			return err
		}
		keep := sl.Stars[:0]
		for _, st := range sl.Stars {
			if st.Who != who {
				keep = append(keep, st)
				continue
			}
			if st.Given {
				if !me.may("meetings/edit_shared") {
					return errMeetingStarsGiven
				}
				takenBack = append(takenBack, st)
			}
		}
		sl.Stars = keep
		if body.Stars > 0 {
			sl.Stars = append(sl.Stars, MeetingStar{Who: who, Stars: body.Stars, For: why, Given: len(takenBack) > 0})
		}
		return nil
	})
	if err == nil {
		// A parent changing stars already given: the person's stars follow, and the feed says so.
		for i, st := range takenBack {
			give := 0
			if i == 0 {
				give = body.Stars
			}
			if d := give - st.Stars; d != 0 {
				s.store.AddStars(who, d)
				s.logMeetingStars(members, MeetingStar{Who: who, Stars: d, For: st.For}, m.Title, "changed", me)
			}
		}
	}
	if errors.Is(err, errMeetingStarsGiven) {
		writeError(w, http.StatusForbidden, "those stars are given already: a parent can take them back")
		return
	}
	s.meetingReply(w, me, m, err)
}

// POST /api/meetings/{id}/end: apply what's settled and end the meeting (see the top). Answers
// what was applied, and what still waits and why.
func (s *Server) handleEndMeeting(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.meetingsOn(w, me) {
		return
	}
	if !me.may("meetings/run") {
		writeError(w, http.StatusForbidden, "whoever runs the meeting ends it")
		return
	}
	members := s.store.Members()
	applied := map[string]int{"jobs": 0, "stars": 0, "votes": 0}
	var waiting []string
	choresOn := s.store.ModuleOn("chores")
	m, err := s.meetings.change(r.PathValue("id"), members, func(m *Meeting) error {
		n, err := s.sendMeetingJobs(m, members)
		applied["jobs"] = n
		if err != nil {
			return err
		}
		for i := range m.Slides {
			sl := &m.Slides[i]
			for k := range sl.Stars {
				st := &sl.Stars[k]
				if st.Given || !choresOn {
					continue
				}
				if _, err := s.store.AddStars(st.Who, st.Stars); err != nil {
					continue // they've left the family: it stays as it was
				}
				st.Given = true
				applied["stars"] += st.Stars
				s.logMeetingStars(members, *st, m.Title, "given", me)
			}
			if len(sl.Options) > 0 && !decided(*sl) {
				if win, _ := voteResult(*sl); win != "" {
					sl.Notes = append(sl.Notes, decidedPrefix+win)
					applied["votes"]++
				}
			}
		}
		return nil
	})
	if err != nil {
		s.meetingReply(w, me, m, err)
		return
	}
	if n, _ := s.meetings.find(m.ID); n != nil && m.Ended == "" {
		m.Ended = familyDay(time.Now()).Format("2006-01-02")
		_ = noteWriteFront(n, [][2]string{{"ended", m.Ended}})
	}
	if len(waiting) > 0 {
		waiting = []string{waiting[0]}
	}
	p := meetingPending(m)
	if len(p.Jobs)+len(p.Stars) > 0 && !choresOn { // Checklists and Chores go together, as Tasks
		waiting = append(waiting, "jobs and points wait on the slides: Tasks is switched off")
	}
	if p.Unassigned > 0 {
		waiting = append(waiting, fmt.Sprintf("%d job(s) nobody took stay on the slides", p.Unassigned))
	}
	for _, v := range p.Votes {
		if len(v.Tied) > 0 {
			waiting = append(waiting, fmt.Sprintf("%q is tied: %s", v.Slide, strings.Join(v.Tied, ", ")))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"meeting": m, "applied": applied, "waiting": waiting, "pending": p,
		"canEdit": me.may("meetings/edit_shared"), "canRun": me.may("meetings/run")})
}

var errMeetingStarsGiven = errors.New("stars given already")

// logMeetingStars puts stars given (or changed) at a meeting in the feed, for whoever can see the
// person's chores: Level is how many (less than 0: taken back).
func (s *Server) logMeetingStars(members []Member, st MeetingStar, meeting, kind string, by *Member) {
	name := st.Who
	for _, p := range members {
		if p.ID == st.Who {
			name = p.Name
		}
	}
	title := st.For
	if title == "" {
		title = meeting
	}
	s.store.AddTimeline(Event{Type: EventStars, Kind: kind, MemberID: st.Who, Name: name, Title: title, Level: st.Stars, Note: by.Name})
}
