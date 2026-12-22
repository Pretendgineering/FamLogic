// Package polls is the one polling capability that Chat, boards, the Feed,
// meetings, event invitations and the dinner poll all reuse (spec XC-POLLS). A
// poll hangs off a host record. It is itself a record in the "polls" family
// that follows the host's audience, so whoever can read the host can see and
// vote in the poll and nobody else can. Votes are kept apart, one row per
// voter, and an anonymous poll stores a one-way hash in place of the voter.
package polls

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Family is the record family and the permission area.
const Family = "polls"

// Limits, in characters and counts.
const (
	MaxQuestionLength = 200
	MaxOptionLength   = 100
	MinOptions        = 2
	MaxOptions        = 20
)

// When results show.
const (
	ResultsAlways     = "always"      // from the start
	ResultsAfterVote  = "after_vote"  // once you have voted, or the poll has closed
	ResultsAfterClose = "after_close" // only when the poll has closed
)

// Errors.
var (
	ErrBad        = errors.New("that poll is not valid")
	ErrClosed     = errors.New("this poll has closed")
	ErrNotAllowed = records.ErrNotAllowed
	ErrNotFound   = records.ErrNotFound
)

// Actor is who is acting, in one group.
type Actor = records.Actor

// HostKindRecord is the default host: any record the actor can read.
const HostKindRecord = "record"

// HostInfo is what a poll needs to know about a host that is not a record: who
// owns it and who may see it, so the poll can follow the same audience.
type HostInfo struct {
	// Area is the permission area people post in on this host ("board",
	// "feed", "meals"). Making a poll needs the same posting permission there,
	// so a poll is never a way around who may write to a place.
	Area     string
	Owner    string // the owner's membership id
	Class    string // records.ClassShared, ClassPrivate or ClassSensitive
	Audience policy.Audience
}

// HostResolver lets a module whose items are not records (a planned meal, for
// example) host polls without keeping a second copy. Host must return
// records.ErrNotFound when the actor cannot read that item.
type HostResolver interface {
	Host(ctx context.Context, a Actor, id string) (HostInfo, error)
}

// Service holds the polls.
type Service struct {
	Records *records.Service
	DB      *sql.DB
	Now     func() time.Time
	// Hosts maps a host kind to its resolver. The kind "record" is built in.
	Hosts map[string]HostResolver
	// Destinations maps a name ("meal", "calendar") to where a closed poll's result can be sent.
	Destinations map[string]Destination
	// Notify tells people a poll has closed. Nil leaves closing notices off.
	Notify Notifier
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// Option is one choice. Votes and Voters are filled only when the person
// reading may see results, and Voters only for a poll that is not anonymous.
type Option struct {
	ID      string
	Text    string
	AddedBy string
	Votes   *int
	Voters  []string
}

// Poll is a poll as its reader sees it.
type Poll struct {
	ID        string
	Revision  int
	HostKind  string
	HostID    string
	Owner     string
	Question  string
	Options   []Option
	Multiple  bool
	Anonymous bool
	Results   string
	AllowAdd  bool
	Closes    string // RFC 3339, empty when it stays open until closed by hand
	ClosedAt  string // RFC 3339, empty while open
	Closed    bool
	Created   time.Time
	// Voted is whether this reader has a vote in; MyChoices are the option ids.
	Voted     bool
	MyChoices []string
	// ResultsVisible says whether Votes are filled for this reader.
	ResultsVisible bool
	VoterCount     *int
	// CanVote and CanClose say what this reader may do now, so a screen shows
	// only controls that will work. The server still checks every call.
	CanVote  bool
	CanClose bool
	// SentTo lists the destinations this poll's result has gone to.
	SentTo []string
}

// Input is a new poll.
type Input struct {
	HostKind  string // "" or "record" for a record; otherwise a registered kind
	HostID    string
	Question  string
	Options   []string
	Multiple  bool
	Anonymous bool
	Results   string
	AllowAdd  bool
	Closes    string
	ChangeID  string
}

func hostKindOf(p map[string]any) string {
	if k := str(p, "hostKind"); k != "" {
		return k
	}
	return HostKindRecord
}

func str(m map[string]any, k string) string { v, _ := m[k].(string); return v }
func flag(m map[string]any, k string) bool  { v, _ := m[k].(bool); return v }
func chars(s string) int                    { return len([]rune(s)) }

type opt struct {
	ID, Text, By string
}

func optionsOf(p map[string]any) []opt {
	raw, _ := p["options"].([]any)
	out := make([]opt, 0, len(raw))
	for _, r := range raw {
		m, _ := r.(map[string]any)
		out = append(out, opt{ID: str(m, "id"), Text: str(m, "text"), By: str(m, "by")})
	}
	return out
}

func optionsPayload(os []opt) []any {
	out := make([]any, 0, len(os))
	for _, o := range os {
		out = append(out, map[string]any{"id": o.ID, "text": o.Text, "by": o.By})
	}
	return out
}

// closedAt is when the poll closed: the earlier of its closing time and the
// moment it was closed by hand, or empty while it is open.
func (s *Service) closedAt(p map[string]any) string {
	manual := str(p, "closedAt")
	timed := ""
	if c := str(p, "closes"); c != "" {
		if t, err := time.Parse(time.RFC3339, c); err == nil && !t.After(s.now()) {
			timed = c
		}
	}
	switch {
	case manual == "":
		return timed
	case timed == "":
		return manual
	}
	mt, _ := time.Parse(time.RFC3339, manual)
	tt, _ := time.Parse(time.RFC3339, timed)
	if tt.Before(mt) {
		return timed
	}
	return manual
}

func (s *Service) voterKey(p map[string]any, membership string) string {
	if !flag(p, "anonymous") {
		return membership
	}
	sum := sha256.Sum256([]byte(str(p, "salt") + "|" + membership))
	return hex.EncodeToString(sum[:])
}

type vote struct {
	voter   string
	choices []string
}

func (s *Service) votes(ctx context.Context, pollID string) ([]vote, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT voter, choices FROM poll_votes WHERE poll_id = ?`, pollID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []vote
	for rows.Next() {
		var v vote
		var raw string
		if err := rows.Scan(&v.voter, &raw); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(raw), &v.choices); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// view builds a poll for one reader.
func (s *Service) view(ctx context.Context, a Actor, r records.Record, me string) (Poll, error) {
	p := r.Payload
	votes, err := s.votes(ctx, r.ID)
	if err != nil {
		return Poll{}, err
	}
	closed := s.closedAt(p)
	pl := Poll{ID: r.ID, Revision: r.Revision, HostKind: hostKindOf(p), HostID: str(p, "host"), Owner: r.OwnerID, Question: str(p, "question"),
		Multiple: flag(p, "multiple"), Anonymous: flag(p, "anonymous"), Results: str(p, "results"), AllowAdd: flag(p, "allowAdd"),
		Closes: str(p, "closes"), ClosedAt: closed, Closed: closed != "", Created: r.CreatedAt}
	mine := s.voterKey(p, me)
	if ok, err := s.Records.Allowed(ctx, a, Family, "interact"); err == nil {
		pl.CanVote = ok && !pl.Closed
	}
	closeAction := "edit_shared"
	if r.OwnerID == me {
		closeAction = "edit_own"
	}
	if ok, err := s.Records.Allowed(ctx, a, Family, closeAction); err == nil {
		pl.CanClose = ok && !pl.Closed
	}
	for _, v := range votes {
		if v.voter == mine {
			pl.Voted, pl.MyChoices = true, v.choices
		}
	}
	switch pl.Results {
	case ResultsAlways:
		pl.ResultsVisible = true
	case ResultsAfterClose:
		pl.ResultsVisible = pl.Closed
	default:
		pl.ResultsVisible = pl.Voted || pl.Closed
	}
	pl.SentTo = s.sentTo(ctx, r.ID)
	counts := map[string]int{}
	voters := map[string][]string{}
	for _, v := range votes {
		for _, c := range v.choices {
			counts[c]++
			if !pl.Anonymous {
				voters[c] = append(voters[c], v.voter)
			}
		}
	}
	for _, o := range optionsOf(p) {
		out := Option{ID: o.ID, Text: o.Text, AddedBy: o.By}
		if pl.ResultsVisible {
			n := counts[o.ID]
			out.Votes = &n
			if !pl.Anonymous {
				vs := voters[o.ID]
				sort.Strings(vs)
				out.Voters = vs
			}
		}
		pl.Options = append(pl.Options, out)
	}
	if pl.ResultsVisible {
		n := len(votes)
		pl.VoterCount = &n
	}
	return pl, nil
}

func (s *Service) load(ctx context.Context, a Actor, id string) (records.Record, error) {
	r, err := s.Records.Get(ctx, a, id)
	if err != nil || r.Family != Family || str(r.Payload, "kind") != "poll" {
		return records.Record{}, ErrNotFound
	}
	return r, nil
}

// Create makes a poll on a host record the actor can read. The poll follows the
// host's audience.
func (s *Service) Create(ctx context.Context, a Actor, in Input) (Poll, error) {
	q := strings.TrimSpace(in.Question)
	if q == "" || chars(q) > MaxQuestionLength {
		return Poll{}, fmt.Errorf("%w: a question is 1 to %d characters", ErrBad, MaxQuestionLength)
	}
	if in.ChangeID == "" || in.HostID == "" {
		return Poll{}, fmt.Errorf("%w: a host and a change id are required", ErrBad)
	}
	results := in.Results
	if results == "" {
		results = ResultsAfterVote
	}
	if results != ResultsAlways && results != ResultsAfterVote && results != ResultsAfterClose {
		return Poll{}, fmt.Errorf("%w: results show always, after you vote or after it closes", ErrBad)
	}
	if in.Closes != "" {
		t, err := time.Parse(time.RFC3339, in.Closes)
		if err != nil || !t.After(s.now()) {
			return Poll{}, fmt.Errorf("%w: a closing time must be in the future", ErrBad)
		}
	}
	if len(in.Options) < MinOptions || len(in.Options) > MaxOptions {
		return Poll{}, fmt.Errorf("%w: give %d to %d options", ErrBad, MinOptions, MaxOptions)
	}
	var os []opt
	seen := map[string]bool{}
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return Poll{}, err
	}
	for _, t := range in.Options {
		t = strings.TrimSpace(t)
		k := strings.ToLower(t)
		if t == "" || chars(t) > MaxOptionLength || seen[k] {
			return Poll{}, fmt.Errorf("%w: each option is 1 to %d characters and different from the others", ErrBad, MaxOptionLength)
		}
		seen[k] = true
		os = append(os, opt{ID: ids.New("opt", s.now()), Text: t, By: me})
	}
	kind := in.HostKind
	if kind == "" {
		kind = HostKindRecord
	}
	var info HostInfo
	if kind == HostKindRecord {
		host, err := s.Records.Get(ctx, a, in.HostID)
		if err != nil {
			return Poll{}, ErrNotFound
		}
		info = HostInfo{Area: host.Family, Owner: host.OwnerID, Class: host.Class, Audience: host.Audience}
	} else {
		res, ok := s.Hosts[kind]
		if !ok {
			return Poll{}, fmt.Errorf("%w: polls cannot hang off that kind of item", ErrBad)
		}
		var err error
		if info, err = res.Host(ctx, a, in.HostID); err != nil {
			return Poll{}, ErrNotFound
		}
	}
	if info.Area != "" {
		action := "create_shared"
		if info.Class == records.ClassPrivate {
			action = "create_personal"
		}
		if ok, err := s.Records.Allowed(ctx, a, info.Area, action); err != nil {
			return Poll{}, err
		} else if !ok {
			return Poll{}, ErrNotAllowed
		}
	}
	class, aud := records.FollowAudience(info.Owner, info.Class, info.Audience, me)
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return Poll{}, err
	}
	res, err := s.Records.Create(ctx, a, records.CreateInput{Family: Family, Schema: 1, Class: class, Audience: aud, ChangeID: in.ChangeID,
		Payload: map[string]any{"kind": "poll", "host": in.HostID, "hostKind": kind, "question": q, "options": optionsPayload(os), "multiple": in.Multiple,
			"anonymous": in.Anonymous, "results": results, "allowAdd": in.AllowAdd, "closes": in.Closes, "closedAt": "", "salt": hex.EncodeToString(salt)}})
	if err != nil {
		return Poll{}, err
	}
	return s.view(ctx, a, res.Record, me)
}

// Get returns one poll the actor can read.
func (s *Service) Get(ctx context.Context, a Actor, id string) (Poll, error) {
	r, err := s.load(ctx, a, id)
	if err != nil {
		return Poll{}, err
	}
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return Poll{}, err
	}
	return s.view(ctx, a, r, me)
}

// CanMake says whether this reader may make polls at all (a shared poll on a
// shared host, or a personal one on their own private host).
func (s *Service) CanMake(ctx context.Context, a Actor) bool {
	for _, act := range []string{"create_shared", "create_personal"} {
		if ok, err := s.Records.Allowed(ctx, a, Family, act); err == nil && ok {
			return true
		}
	}
	return false
}

// OnHost lists the polls on one host (kind "" means a record) that the actor can read, oldest first.
func (s *Service) OnHost(ctx context.Context, a Actor, kind, hostID string) ([]Poll, error) {
	if kind == "" {
		kind = HostKindRecord
	}
	recs, err := s.Records.List(ctx, a, Family)
	if err != nil {
		return nil, err
	}
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return nil, err
	}
	var out []Poll
	for i := len(recs) - 1; i >= 0; i-- {
		r := recs[i]
		if str(r.Payload, "kind") != "poll" || str(r.Payload, "host") != hostID || hostKindOf(r.Payload) != kind {
			continue
		}
		pl, err := s.view(ctx, a, r, me)
		if err != nil {
			return nil, err
		}
		out = append(out, pl)
	}
	return out, nil
}

func (s *Service) interact(ctx context.Context, a Actor) error {
	ok, err := s.Records.Allowed(ctx, a, Family, "interact")
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotAllowed
	}
	return nil
}

// Vote records or changes the actor's vote. An empty list takes the vote back.
// Votes can change until the poll closes.
func (s *Service) Vote(ctx context.Context, a Actor, pollID string, choices []string) (Poll, error) {
	r, err := s.load(ctx, a, pollID)
	if err != nil {
		return Poll{}, err
	}
	if err := s.interact(ctx, a); err != nil {
		return Poll{}, err
	}
	if s.closedAt(r.Payload) != "" {
		return Poll{}, ErrClosed
	}
	if len(choices) > 1 && !flag(r.Payload, "multiple") {
		return Poll{}, fmt.Errorf("%w: choose one option", ErrBad)
	}
	valid := map[string]bool{}
	for _, o := range optionsOf(r.Payload) {
		valid[o.ID] = true
	}
	seen := map[string]bool{}
	for _, c := range choices {
		if !valid[c] || seen[c] {
			return Poll{}, fmt.Errorf("%w: that option is not on this poll", ErrBad)
		}
		seen[c] = true
	}
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return Poll{}, err
	}
	key := s.voterKey(r.Payload, me)
	if len(choices) == 0 {
		_, err = s.DB.ExecContext(ctx, `DELETE FROM poll_votes WHERE poll_id = ? AND voter = ?`, pollID, key)
	} else {
		raw, _ := json.Marshal(choices)
		_, err = s.DB.ExecContext(ctx, `INSERT INTO poll_votes (poll_id, voter, choices, updated_at) VALUES (?, ?, ?, ?)
			ON CONFLICT (poll_id, voter) DO UPDATE SET choices = excluded.choices, updated_at = excluded.updated_at`,
			pollID, key, string(raw), s.now().Format(time.RFC3339Nano))
	}
	if err != nil {
		return Poll{}, err
	}
	return s.view(ctx, a, r, me)
}

// AddOption lets a participant add a choice, when the poll allows it.
func (s *Service) AddOption(ctx context.Context, a Actor, pollID, text, changeID string) (Poll, error) {
	text = strings.TrimSpace(text)
	if text == "" || chars(text) > MaxOptionLength || changeID == "" {
		return Poll{}, fmt.Errorf("%w: an option is 1 to %d characters", ErrBad, MaxOptionLength)
	}
	r, err := s.load(ctx, a, pollID)
	if err != nil {
		return Poll{}, err
	}
	if !flag(r.Payload, "allowAdd") {
		return Poll{}, fmt.Errorf("%w: this poll does not take new options", ErrBad)
	}
	if err := s.interact(ctx, a); err != nil {
		return Poll{}, err
	}
	if s.closedAt(r.Payload) != "" {
		return Poll{}, ErrClosed
	}
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return Poll{}, err
	}
	os := optionsOf(r.Payload)
	if len(os) >= MaxOptions {
		return Poll{}, fmt.Errorf("%w: a poll holds up to %d options", ErrBad, MaxOptions)
	}
	for _, o := range os {
		if strings.EqualFold(o.Text, text) {
			return Poll{}, fmt.Errorf("%w: that option is already there", ErrBad)
		}
	}
	os = append(os, opt{ID: ids.New("opt", s.now()), Text: text, By: me})
	res, err := s.Records.UpdateGranted(ctx, a, pollID, r.Revision, map[string]any{"options": optionsPayload(os)}, changeID, "interact")
	if err != nil {
		return Poll{}, err
	}
	return s.view(ctx, a, res.Record, me)
}

// Close ends a poll now. Its maker can; anyone else needs edit_shared on polls.
func (s *Service) Close(ctx context.Context, a Actor, pollID, changeID string) (Poll, error) {
	r, err := s.load(ctx, a, pollID)
	if err != nil {
		return Poll{}, err
	}
	if changeID == "" {
		return Poll{}, fmt.Errorf("%w: a change id is required", ErrBad)
	}
	if s.closedAt(r.Payload) != "" {
		return Poll{}, ErrClosed
	}
	res, err := s.Records.Update(ctx, a, pollID, r.Revision, map[string]any{"closedAt": s.now().Format(time.RFC3339)}, changeID)
	if err != nil {
		return Poll{}, err
	}
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return Poll{}, err
	}
	return s.view(ctx, a, res.Record, me)
}

// Delete moves a poll to the recycle bin; its votes stay for a restore.
func (s *Service) Delete(ctx context.Context, a Actor, id string) error {
	if _, err := s.load(ctx, a, id); err != nil {
		return err
	}
	return s.Records.Delete(ctx, a, id)
}
