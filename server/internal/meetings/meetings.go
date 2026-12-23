// Package meetings is Family Meetings (spec 06AK): an agenda clicked through topic
// by topic, with notes, jobs that someone is given or volunteers for, and a close
// that previews what will be created and then makes each accepted task once.
//
// A meeting is one record in family "meetings". Presenter authority (who runs it)
// is the organizer or anyone who may edit shared meetings; taking a job is its own
// small grant (interact), so a meeting never opens anyone's personal lists, and a
// volunteered job or a vote never publishes minutes or awards anything by itself.
package meetings

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Family is the record family and permission area; Tool is the Tools catalog id.
const (
	Family = "meetings"
	Tool   = "meeting"
)

// Meeting states.
const (
	StatePlanned = "planned"
	StateRunning = "running"
	StateEnded   = "ended"
	// StateSkipped is a planned meeting whose date passed without being started.
	// Its own topics move to the next meeting, once.
	StateSkipped = "skipped"
)

const typeSettings = "settings"

// Errors, safe to show.
var (
	ErrBad        = errors.New("that is not valid")
	ErrNotAllowed = records.ErrNotAllowed
	ErrNotFound   = records.ErrNotFound
	ErrOff        = errors.New("Family meetings are switched off for this group.")
	ErrState      = errors.New("that cannot be done to a meeting in this state")
)

// Job is a piece of follow-up work from a topic. Someone is named, or it is open
// and anyone with the interact grant may volunteer. Task is set once the task
// exists, which is what makes confirming twice a no-op.
type Job struct {
	ID       string `json:"id"`
	Text     string `json:"text"`
	Assignee string `json:"assignee"` // membership id, empty while open
	Due      string `json:"due"`      // a date, optional
	Task     bool   `json:"task"`
}

// Item is one topic: a slide with text, jobs and notes.
type Item struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Text  string `json:"text"`
	Notes string `json:"notes"`
	Jobs  []Job  `json:"jobs"`
	// Standing is the id of the recurring item this topic came from, if any.
	Standing string `json:"standing"`
	// Carried is true for a topic moved over from a skipped meeting.
	Carried bool `json:"carried"`
}

// Meeting is a meeting as a person sees it.
type Meeting struct {
	ID        string      `json:"id"`
	Revision  int         `json:"revision"`
	Title     string      `json:"title"`
	Scheduled string      `json:"scheduled"` // a date or empty
	State     string      `json:"state"`
	Organizer string      `json:"organizer"` // membership id
	Chair     string      `json:"chair"`     // membership id; runs the meeting with the organizer
	Items     []Item      `json:"items"`
	Minutes   string      `json:"minutes"`
	EndedAt   string      `json:"endedAt"`
	Stars     []StarAward `json:"stars"`
	Can       []string    `json:"can"` // run, volunteer
}

// ItemInput is a topic being written.
type ItemInput struct {
	ID    string // keep an existing topic's id so its jobs stay linked
	Title string
	Text  string
	Notes string
	Jobs  []JobInput
}

// JobInput is a job being written.
type JobInput struct {
	ID       string
	Text     string
	Assignee string
	Due      string
}

// Input makes a meeting.
type Input struct {
	Title     string
	Scheduled string
	Items     []ItemInput
	ChangeID  string
}

// TaskMaker makes a task as a member of the group; the change id makes a repeat a no-op.
type TaskMaker interface {
	MakeTask(ctx context.Context, groupID, asMembership, title, notes, due string, assignees []string, changeID string) error
}

// Service runs meetings.
type Service struct {
	Records *records.Service
	Allow   records.Authorize
	// Enabled says whether the group has the tool on. Nil means always on.
	Enabled func(ctx context.Context, groupID, toolID string) (bool, error)
	// Tasks makes the tasks a close creates. Nil means a close can make none.
	Tasks TaskMaker
	// Rotation lets the chair follow a chore's rotation. Without it the chair is the organizer.
	Rotation Rotations
	// Stars posts the stars a meeting gives. Nil means a meeting cannot give any.
	Stars StarAwarder
	Now   func() time.Time
}

// Rotations is the chore rotation a meeting's chair can share: one rotation, one
// place to edit it, with its eligibility and absences.
type Rotations interface {
	PreviewTurns(ctx context.Context, a records.Actor, choreID string, dates []string) ([]string, error)
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// gate checks the tool is on and returns the actor's membership id.
func (s *Service) gate(ctx context.Context, a records.Actor) (string, error) {
	if s.Enabled != nil {
		on, err := s.Enabled(ctx, a.GroupID, Tool)
		if err != nil {
			return "", err
		}
		if !on {
			return "", ErrOff
		}
	}
	var id string
	err := s.Records.DB.QueryRowContext(ctx, `SELECT id FROM memberships WHERE group_id = ? AND account_id = ? AND removed_at IS NULL`, a.GroupID, a.AccountID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

func (s *Service) may(ctx context.Context, a records.Actor, action string) bool {
	ok, err := s.Allow(ctx, a.AccountID, a.GroupID, Family, action)
	return err == nil && ok
}

func str(p map[string]any, k string) string { v, _ := p[k].(string); return v }

func validText(s string, max int) bool {
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= max && !strings.ContainsRune(s, 0)
}

func day(s string) bool { _, err := time.Parse("2006-01-02", s); return err == nil }

func (in ItemInput) check() error {
	if t := strings.TrimSpace(in.Title); t == "" || !validText(t, 120) {
		return fmt.Errorf("%w: give each topic a title of up to 120 characters", ErrBad)
	}
	if !validText(in.Text, 4000) || !validText(in.Notes, 8000) {
		return fmt.Errorf("%w: a topic's text or notes are too long", ErrBad)
	}
	if len(in.Jobs) > 30 {
		return fmt.Errorf("%w: a topic can have up to 30 jobs", ErrBad)
	}
	for _, j := range in.Jobs {
		if t := strings.TrimSpace(j.Text); t == "" || !validText(t, 200) {
			return fmt.Errorf("%w: give each job some text of up to 200 characters", ErrBad)
		}
		if j.Due != "" && !day(j.Due) {
			return fmt.Errorf("%w: a job's due date is a date", ErrBad)
		}
	}
	return nil
}

func checkItems(items []ItemInput) error {
	if len(items) > 40 {
		return fmt.Errorf("%w: a meeting can have up to 40 topics", ErrBad)
	}
	for _, it := range items {
		if err := it.check(); err != nil {
			return err
		}
	}
	return nil
}

// checkAssignees makes sure everyone named on a job belongs to this group.
func (s *Service) checkAssignees(ctx context.Context, group string, items []ItemInput) error {
	for _, it := range items {
		for _, j := range it.Jobs {
			if j.Assignee == "" {
				continue
			}
			var n int
			if err := s.Records.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, j.Assignee, group).Scan(&n); err != nil {
				return err
			}
			if n != 1 {
				return fmt.Errorf("%w: a job can only be given to a member of this group", ErrBad)
			}
		}
	}
	return nil
}

// itemsOut turns input into stored topics, keeping ids and the task markers of
// jobs that already exist so rewriting the agenda never loses what was made.
func (s *Service) itemsOut(in []ItemInput, old []Item) []any {
	made := map[string]bool{}
	origin := map[string]Item{}
	for _, it := range old {
		origin[it.ID] = it
		for _, j := range it.Jobs {
			made[j.ID] = j.Task
		}
	}
	out := make([]any, 0, len(in))
	for _, it := range in {
		id := it.ID
		if id == "" {
			id = ids.New("mti", s.now())
		}
		jobs := make([]any, 0, len(it.Jobs))
		for _, j := range it.Jobs {
			jid := j.ID
			if jid == "" {
				jid = ids.New("mtj", s.now())
			}
			jobs = append(jobs, map[string]any{"id": jid, "text": strings.TrimSpace(j.Text), "assignee": j.Assignee, "due": j.Due, "task": made[jid]})
		}
		o := origin[id] // a rewrite keeps where a topic came from
		out = append(out, map[string]any{"id": id, "title": strings.TrimSpace(it.Title), "text": it.Text, "notes": it.Notes, "jobs": jobs, "standing": o.Standing, "carried": o.Carried})
	}
	return out
}

func anyList(v any) []any { l, _ := v.([]any); return l }

func itemsOf(v any) []Item {
	out := []Item{}
	for _, x := range anyList(v) {
		m, _ := x.(map[string]any)
		carried, _ := m["carried"].(bool)
		it := Item{ID: str(m, "id"), Title: str(m, "title"), Text: str(m, "text"), Notes: str(m, "notes"), Standing: str(m, "standing"), Carried: carried, Jobs: []Job{}}
		for _, y := range anyList(m["jobs"]) {
			jm, _ := y.(map[string]any)
			task, _ := jm["task"].(bool)
			it.Jobs = append(it.Jobs, Job{ID: str(jm, "id"), Text: str(jm, "text"), Assignee: str(jm, "assignee"), Due: str(jm, "due"), Task: task})
		}
		out = append(out, it)
	}
	return out
}

func (s *Service) meetingOf(ctx context.Context, a records.Actor, r records.Record) Meeting {
	m := Meeting{ID: r.ID, Revision: r.Revision, Title: str(r.Payload, "title"), Scheduled: str(r.Payload, "scheduled"), State: str(r.Payload, "state"),
		Organizer: str(r.Payload, "organizer"), Chair: str(r.Payload, "chair"), Items: itemsOf(r.Payload["items"]), Minutes: str(r.Payload, "minutes"), EndedAt: str(r.Payload, "ended_at"), Stars: starsOf(r.Payload["stars"]), Can: []string{}}
	if s.canRun(ctx, a, r) {
		m.Can = append(m.Can, "run")
	}
	if m.State != StateEnded && s.may(ctx, a, "interact") {
		m.Can = append(m.Can, "volunteer")
	}
	return m
}

// canRun says whether the actor holds presenter authority: the person who made
// the meeting, or anyone who may edit shared meetings.
func (s *Service) canRun(ctx context.Context, a records.Actor, r records.Record) bool {
	if chair := str(r.Payload, "chair"); chair != "" && chair != str(r.Payload, "organizer") {
		var mine string
		if err := s.Records.DB.QueryRowContext(ctx, `SELECT id FROM memberships WHERE group_id = ? AND account_id = ? AND removed_at IS NULL`, a.GroupID, a.AccountID).Scan(&mine); err == nil && mine == chair && s.may(ctx, a, "view") {
			return true // the chair runs the meeting they chair
		}
	}
	if r.CreatedBy == a.AccountID {
		return s.may(ctx, a, "edit_own") || s.may(ctx, a, "edit_shared")
	}
	return s.may(ctx, a, "edit_shared")
}

func (s *Service) create(ctx context.Context, a records.Actor, payload map[string]any, changeID string) (records.Record, error) {
	if changeID == "" {
		return records.Record{}, fmt.Errorf("%w: missing change id", ErrBad)
	}
	res, err := s.Records.Create(ctx, a, records.CreateInput{Family: Family, Schema: 1, Class: records.ClassShared,
		Audience: policy.Audience{Kind: policy.AudienceEveryone}, Payload: payload, ChangeID: changeID})
	return res.Record, err
}

// Create makes a meeting from a short agenda.
func (s *Service) Create(ctx context.Context, a records.Actor, in Input) (Meeting, error) {
	mem, err := s.gate(ctx, a)
	if err != nil {
		return Meeting{}, err
	}
	if t := strings.TrimSpace(in.Title); t == "" || !validText(t, 120) {
		return Meeting{}, fmt.Errorf("%w: give the meeting a title of up to 120 characters", ErrBad)
	}
	if in.Scheduled != "" && !day(in.Scheduled) {
		return Meeting{}, fmt.Errorf("%w: the meeting date is a date", ErrBad)
	}
	if err := checkItems(in.Items); err != nil {
		return Meeting{}, err
	}
	if err := s.checkAssignees(ctx, a.GroupID, in.Items); err != nil {
		return Meeting{}, err
	}
	pre, skipped, chair, err := s.compose(ctx, a, mem, in)
	if err != nil {
		return Meeting{}, err
	}
	mine := s.itemsOut(in.Items, nil)
	r, err := s.create(ctx, a, map[string]any{"type": "meeting", "title": strings.TrimSpace(in.Title), "scheduled": in.Scheduled, "state": StatePlanned,
		"organizer": mem, "chair": chair, "items": append(pre, mine...), "minutes": ""}, in.ChangeID)
	if err != nil {
		return Meeting{}, err
	}
	for _, k := range skipped { // their topics have moved over; they will not move again
		if _, err := s.Records.UpdateGranted(ctx, a, k.ID, k.Revision, map[string]any{"state": StateSkipped}, in.ChangeID+":skip:"+k.ID, "-"); err != nil {
			return Meeting{}, err
		}
	}
	return s.meetingOf(ctx, a, r), nil
}

// List returns the meetings the actor may see, newest first by date made.
func (s *Service) List(ctx context.Context, a records.Actor) ([]Meeting, error) {
	if _, err := s.gate(ctx, a); err != nil {
		return nil, err
	}
	rs, err := s.Records.List(ctx, a, Family)
	if err != nil {
		return nil, err
	}
	out := []Meeting{}
	for i := len(rs) - 1; i >= 0; i-- {
		if str(rs[i].Payload, "type") == typeSettings {
			continue
		}
		out = append(out, s.meetingOf(ctx, a, rs[i]))
	}
	return out, nil
}

func (s *Service) get(ctx context.Context, a records.Actor, id string) (records.Record, error) {
	r, err := s.Records.Get(ctx, a, id)
	if err != nil || r.Family != Family || str(r.Payload, "type") == typeSettings {
		return records.Record{}, ErrNotFound
	}
	return r, nil
}

// Get returns one meeting.
func (s *Service) Get(ctx context.Context, a records.Actor, id string) (Meeting, error) {
	if _, err := s.gate(ctx, a); err != nil {
		return Meeting{}, err
	}
	r, err := s.get(ctx, a, id)
	if err != nil {
		return Meeting{}, err
	}
	return s.meetingOf(ctx, a, r), nil
}

// Edit is a change to a meeting that has not ended.
type Edit struct {
	Title     *string
	Scheduled *string
	Items     *[]ItemInput
	Minutes   *string
	Chair     *string // a manual override of who chairs
}

// Update changes the title, date, agenda or minutes. Only someone with presenter
// authority may, and an ended meeting is closed to changes.
func (s *Service) Update(ctx context.Context, a records.Actor, id string, base int, e Edit, changeID string) (Meeting, error) {
	if _, err := s.gate(ctx, a); err != nil {
		return Meeting{}, err
	}
	r, err := s.get(ctx, a, id)
	if err != nil {
		return Meeting{}, err
	}
	if !s.canRun(ctx, a, r) {
		return Meeting{}, ErrNotAllowed
	}
	if str(r.Payload, "state") == StateEnded {
		return Meeting{}, ErrState
	}
	patch := map[string]any{}
	if e.Title != nil {
		if t := strings.TrimSpace(*e.Title); t == "" || !validText(t, 120) {
			return Meeting{}, fmt.Errorf("%w: give the meeting a title of up to 120 characters", ErrBad)
		}
		patch["title"] = strings.TrimSpace(*e.Title)
	}
	if e.Scheduled != nil {
		if *e.Scheduled != "" && !day(*e.Scheduled) {
			return Meeting{}, fmt.Errorf("%w: the meeting date is a date", ErrBad)
		}
		patch["scheduled"] = *e.Scheduled
	}
	if e.Items != nil {
		if err := checkItems(*e.Items); err != nil {
			return Meeting{}, err
		}
		if err := s.checkAssignees(ctx, a.GroupID, *e.Items); err != nil {
			return Meeting{}, err
		}
		patch["items"] = s.itemsOut(*e.Items, itemsOf(r.Payload["items"]))
	}
	if e.Chair != nil {
		var n int
		if err := s.Records.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, *e.Chair, a.GroupID).Scan(&n); err != nil {
			return Meeting{}, err
		}
		if n != 1 {
			return Meeting{}, fmt.Errorf("%w: the chair must be a member of this group", ErrBad)
		}
		patch["chair"] = *e.Chair
	}
	if e.Minutes != nil {
		if !validText(*e.Minutes, 20000) {
			return Meeting{}, fmt.Errorf("%w: the minutes are too long", ErrBad)
		}
		patch["minutes"] = *e.Minutes
	}
	res, err := s.Records.UpdateGranted(ctx, a, id, base, patch, changeID, "-") // canRun was checked above
	if err != nil {
		return Meeting{}, err
	}
	return s.meetingOf(ctx, a, res.Record), nil
}

// Start opens a planned meeting. Starting a running meeting again does nothing.
func (s *Service) Start(ctx context.Context, a records.Actor, id string, changeID string) (Meeting, error) {
	if _, err := s.gate(ctx, a); err != nil {
		return Meeting{}, err
	}
	r, err := s.get(ctx, a, id)
	if err != nil {
		return Meeting{}, err
	}
	if !s.canRun(ctx, a, r) {
		return Meeting{}, ErrNotAllowed
	}
	switch str(r.Payload, "state") {
	case StateRunning:
		return s.meetingOf(ctx, a, r), nil
	case StateEnded:
		return Meeting{}, ErrState
	}
	res, err := s.Records.UpdateGranted(ctx, a, id, r.Revision, map[string]any{"state": StateRunning}, changeID, "-")
	if err != nil {
		return Meeting{}, err
	}
	return s.meetingOf(ctx, a, res.Record), nil
}

// Volunteer takes an open job, or gives it up again. Two people reaching for the
// same job leave one winner: the second is told it is taken. It needs only the
// interact grant, never editing, and touches nothing but that one job.
func (s *Service) Volunteer(ctx context.Context, a records.Actor, id, jobID string, take bool, changeID string) (Meeting, error) {
	mem, err := s.gate(ctx, a)
	if err != nil {
		return Meeting{}, err
	}
	if !s.may(ctx, a, "interact") {
		return Meeting{}, ErrNotAllowed
	}
	for try := 0; try < 3; try++ {
		r, err := s.get(ctx, a, id)
		if err != nil {
			return Meeting{}, err
		}
		if str(r.Payload, "state") == StateEnded {
			return Meeting{}, ErrState
		}
		items := anyList(r.Payload["items"])
		found := false
		for _, x := range items {
			im, _ := x.(map[string]any)
			for _, y := range anyList(im["jobs"]) {
				jm, _ := y.(map[string]any)
				if str(jm, "id") != jobID {
					continue
				}
				found = true
				if tk, _ := jm["task"].(bool); tk {
					return Meeting{}, ErrState
				}
				cur := str(jm, "assignee")
				switch {
				case take && cur == mem, !take && cur == "":
					return s.meetingOf(ctx, a, r), nil // already as asked
				case take && cur != "":
					return Meeting{}, fmt.Errorf("%w: someone has already taken that job", ErrState)
				case !take && cur != mem:
					return Meeting{}, ErrNotAllowed // only your own job can be given up here
				}
				if take {
					jm["assignee"] = mem
				} else {
					jm["assignee"] = ""
				}
			}
		}
		if !found {
			return Meeting{}, ErrNotFound
		}
		res, err := s.Records.UpdateGranted(ctx, a, id, r.Revision, map[string]any{"items": items}, changeID, "interact")
		if err != nil {
			return Meeting{}, err
		}
		if res.Merged && len(res.Conflicts) > 0 {
			continue // someone else changed the agenda at the same moment: look again
		}
		return s.meetingOf(ctx, a, res.Record), nil
	}
	return Meeting{}, fmt.Errorf("%w: the meeting changed while you were taking that job; try again", ErrState)
}

// Planned is one task the close would make.
type Planned struct {
	Item     string `json:"item"`
	Job      string `json:"job"`
	Text     string `json:"text"`
	Assignee string `json:"assignee"`
	Due      string `json:"due"`
	Done     bool   `json:"done"` // already made, so not made again
}

// Preview is what closing would do: the jobs that would become tasks, which jobs
// still have nobody, and the minutes as they stand.
type Preview struct {
	Planned    []Planned `json:"planned"`
	Unassigned []Planned `json:"unassigned"`
	Minutes    string    `json:"minutes"`
}

// Preview lists what ending the meeting would create. It changes nothing.
func (s *Service) Preview(ctx context.Context, a records.Actor, id string) (Preview, error) {
	if _, err := s.gate(ctx, a); err != nil {
		return Preview{}, err
	}
	r, err := s.get(ctx, a, id)
	if err != nil {
		return Preview{}, err
	}
	if !s.canRun(ctx, a, r) {
		return Preview{}, ErrNotAllowed
	}
	p := Preview{Planned: []Planned{}, Unassigned: []Planned{}, Minutes: str(r.Payload, "minutes")}
	for _, it := range itemsOf(r.Payload["items"]) {
		for _, j := range it.Jobs {
			pl := Planned{Item: it.ID, Job: j.ID, Text: j.Text, Assignee: j.Assignee, Due: j.Due, Done: j.Task}
			if j.Assignee == "" {
				p.Unassigned = append(p.Unassigned, pl)
				continue
			}
			p.Planned = append(p.Planned, pl)
		}
	}
	return p, nil
}

// End closes the meeting and makes one task for each job in accept. A job that
// has nobody, or is not in accept, is left as a note in the minutes and makes no
// task. Each task has a change id of the meeting and the job, so closing again, a
// reconnect or a retry after a failure makes none twice. A failure to make one
// task leaves the meeting open with what was made recorded, so the same close can
// be run again.
func (s *Service) End(ctx context.Context, a records.Actor, id string, accept []string, changeID string) (Meeting, error) {
	mem, err := s.gate(ctx, a)
	if err != nil {
		return Meeting{}, err
	}
	r, err := s.get(ctx, a, id)
	if err != nil {
		return Meeting{}, err
	}
	if !s.canRun(ctx, a, r) {
		return Meeting{}, ErrNotAllowed
	}
	if str(r.Payload, "state") == StateEnded {
		return s.meetingOf(ctx, a, r), nil // closed already; nothing more to make
	}
	want := map[string]bool{}
	for _, j := range accept {
		want[j] = true
	}
	items := anyList(r.Payload["items"])
	title := str(r.Payload, "title")
	var failed error
	for _, x := range items {
		im, _ := x.(map[string]any)
		for _, y := range anyList(im["jobs"]) {
			jm, _ := y.(map[string]any)
			jid := str(jm, "id")
			if !want[jid] || str(jm, "assignee") == "" {
				continue
			}
			if done, _ := jm["task"].(bool); done {
				continue
			}
			due := ""
			if d := str(jm, "due"); d != "" {
				due = d + "T09:00:00Z"
			}
			if s.Tasks == nil {
				return Meeting{}, fmt.Errorf("%w: tasks are not available here", ErrState)
			}
			if err := s.Tasks.MakeTask(ctx, a.GroupID, mem, str(jm, "text"), "From the meeting: "+title+" — "+str(im, "title"), due, []string{str(jm, "assignee")}, "meeting:"+id+":"+jid); err != nil {
				failed = err
				continue
			}
			jm["task"] = true
		}
	}
	patch := map[string]any{"items": items}
	if failed == nil {
		patch["state"] = StateEnded
		patch["ended_at"] = s.now().Format(time.RFC3339)
	}
	res, err := s.Records.UpdateGranted(ctx, a, id, r.Revision, patch, changeID, "-")
	if err != nil {
		return Meeting{}, err
	}
	if failed != nil {
		return s.meetingOf(ctx, a, res.Record), fmt.Errorf("%w: some tasks could not be made; close again to finish", ErrState)
	}
	return s.meetingOf(ctx, a, res.Record), nil
}

// Delete moves a meeting to the recycle bin.
func (s *Service) Delete(ctx context.Context, a records.Actor, id string) error {
	if _, err := s.gate(ctx, a); err != nil {
		return err
	}
	if _, err := s.get(ctx, a, id); err != nil {
		return err
	}
	return s.Records.Delete(ctx, a, id)
}

// ForNote is a meeting as the vault bridge needs it: what the record says, without
// anyone's rights. A settings record is not a meeting and reports false.
func ForNote(r records.Record) (Meeting, bool) {
	if str(r.Payload, "type") == typeSettings {
		return Meeting{}, false
	}
	return Meeting{ID: r.ID, Revision: r.Revision, Title: str(r.Payload, "title"), Scheduled: str(r.Payload, "scheduled"), State: str(r.Payload, "state"),
		Organizer: str(r.Payload, "organizer"), Chair: str(r.Payload, "chair"), Items: itemsOf(r.Payload["items"]), Minutes: str(r.Payload, "minutes"), EndedAt: str(r.Payload, "ended_at"), Stars: starsOf(r.Payload["stars"]), Can: []string{}}, true
}
