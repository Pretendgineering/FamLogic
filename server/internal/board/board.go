// Package board is the Bulletin Board (spec 06O): named boards, each with its
// own audience, holding notices that stay until they expire or are removed. A
// board and a notice are records in the "board" family, so reading and writing
// follow the group's permissions, and a notice always follows its board's
// audience: whoever may see the board sees its notices, and nobody else does.
package board

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Family is the record family and the permission area.
const Family = "board"

const (
	kindBoard  = "board"
	kindNotice = "notice"
	kindAck    = "ack"
	// MaxNameLength and MaxTextLength are in characters.
	MaxNameLength  = 80
	MaxTitleLength = 120
	MaxTextLength  = 4000
)

// Priority orders notices on a board: urgent first, then normal, then low.
const (
	PriorityUrgent = "urgent"
	PriorityNormal = "normal"
	PriorityLow    = "low"
)

var rank = map[string]int{PriorityUrgent: 0, PriorityNormal: 1, PriorityLow: 2}

// Errors.
var (
	ErrBad        = errors.New("that board item is not valid")
	ErrNotAllowed = records.ErrNotAllowed
	ErrNotFound   = records.ErrNotFound
)

// Actor is who is acting, in one group.
type Actor = records.Actor

// Service holds the boards.
type Service struct {
	Records *records.Service
	Now     func() time.Time
	// DB, Allow and Notify are used only by the acknowledgement reminder sweep; without them
	// the board works as before and no reminder is sent.
	DB     *sql.DB
	Allow  records.Authorize
	Notify Notifier
	// Events lets a notice be linked to a calendar event and expire with it. Without it a link is refused.
	Events EventTimes
}

// EventTimes is what the board needs of the calendar to expire a notice with its event.
type EventTimes interface {
	// EventWindow returns the start and end of the first occurrence that has not ended by since,
	// and gone when the event was removed or has no occurrence left.
	EventWindow(ctx context.Context, groupID, eventID string, since time.Time) (start, end time.Time, gone bool, err error)
	// EventVisible says whether the actor may see the event.
	EventVisible(ctx context.Context, a records.Actor, eventID string) (bool, error)
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// Board is a named board as its reader sees it.
type Board struct {
	ID       string
	Revision int
	Name     string
	Owner    string
	Private  bool
	Audience policy.Audience
	// CanPost and CanRemove say what this member may do here; the server still checks every request.
	CanPost   bool
	CanRemove bool
}

// BoardInput is a new board. With no audience it is private to its maker.
type BoardInput struct {
	Name     string
	Audience *policy.Audience
	ChangeID string
}

// Notice is a notice as its reader sees it.
type Notice struct {
	ID       string
	Revision int
	BoardID  string
	Author   string
	Title    string
	Text     string
	Priority string
	Pinned   bool
	Expires  string // RFC 3339, empty when it stays until removed
	Posted   time.Time
	// CanRemove says whether this member may remove the notice.
	CanRemove bool
	// Required marks a notice its author wants people to acknowledge. Seeing it
	// never counts as acknowledging; a person does that on purpose.
	Required bool
	// Event links the notice to a calendar event; it expires with it. At is "start" or "end" and
	// OffsetMinutes moves the expiry (negative is before). Empty Event means no link.
	Event       string
	EventAt     string
	EventOffset int
	// AckDeadline is when the author wants acknowledgements by (RFC 3339); empty for none.
	AckDeadline string
	// Acknowledged says whether this member has acknowledged it.
	Acknowledged bool
	// AcknowledgedBy names who has, in order, for the author only; for everyone else it is empty.
	AcknowledgedBy []string
}

// NoticeInput is a new notice.
type NoticeInput struct {
	BoardID  string
	Title    string
	Text     string
	Priority string
	Pinned   bool
	Expires  string
	Required bool
	// AckDeadline needs Required; it must be in the future.
	AckDeadline string
	// Event, EventAt and EventOffset link the notice to a calendar event it expires with. When an
	// event is linked, Expires must be empty.
	Event       string
	EventAt     string
	EventOffset int
	// Notify tells the other people who can read the board that there is a new notice. The caller sets it:
	// the usual is yes, unless the poster says not to.
	Notify   bool
	ChangeID string
}

func str(m map[string]any, k string) string { v, _ := m[k].(string); return v }

func classFor(a *policy.Audience) (string, policy.Audience) {
	if a == nil || a.Kind == policy.AudiencePrivate || a.Kind == "" {
		return records.ClassPrivate, policy.Audience{Kind: policy.AudiencePrivate}
	}
	return records.ClassShared, *a
}

func boardOf(r records.Record) Board {
	b := Board{ID: r.ID, Revision: r.Revision, Name: str(r.Payload, "name"), Owner: r.OwnerID, Private: r.Class == records.ClassPrivate, Audience: r.Audience}
	if b.Private {
		b.Audience = policy.Audience{Kind: policy.AudiencePrivate}
	}
	return b
}

func noticeOf(r records.Record) Notice {
	p := r.Payload
	pinned, _ := p["pinned"].(bool)
	required, _ := p["required"].(bool)
	return Notice{ID: r.ID, Revision: r.Revision, BoardID: str(p, "board"), Author: r.OwnerID, Title: str(p, "title"), Text: str(p, "text"),
		Priority: str(p, "priority"), Pinned: pinned, Expires: str(p, "expires"), Posted: r.CreatedAt, Required: required, AckDeadline: str(p, "ackDeadline"), Event: str(p, "event"), EventAt: str(p, "eventAt"), EventOffset: intOf(p["eventOffset"])}
}

func intOf(v any) int {
	switch x := v.(type) {
	case int:
		return x
	case int64:
		return int(x)
	case float64:
		return int(x)
	}
	return 0
}

func chars(s string) int { return len([]rune(s)) }

// CreateBoard makes a board. Making one needs the same permission as posting
// to the board area.
func (s *Service) CreateBoard(ctx context.Context, a Actor, in BoardInput) (Board, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" || chars(name) > MaxNameLength {
		return Board{}, fmt.Errorf("%w: a board name is 1 to %d characters", ErrBad, MaxNameLength)
	}
	if in.ChangeID == "" {
		return Board{}, fmt.Errorf("%w: a change id is required", ErrBad)
	}
	class, aud := classFor(in.Audience)
	res, err := s.Records.Create(ctx, a, records.CreateInput{Family: Family, Schema: 1, Class: class, Audience: aud, ChangeID: in.ChangeID,
		Payload: map[string]any{"kind": kindBoard, "name": name}})
	if err != nil {
		return Board{}, err
	}
	b2 := boardOf(res.Record)
	b2.CanPost, b2.CanRemove = true, true // the maker of a board can post to it and remove it
	return b2, nil
}

// can is what this member's permissions allow in the board area.
type can struct{ shared, personal, own, others bool }

func (s *Service) can(ctx context.Context, a Actor) (can, error) {
	var c can
	for _, x := range []struct {
		p      *bool
		action string
	}{{&c.shared, "create_shared"}, {&c.personal, "create_personal"}, {&c.own, "delete_own"}, {&c.others, "delete_shared"}} {
		ok, err := s.Records.Allowed(ctx, a, Family, x.action)
		if err != nil {
			return c, err
		}
		*x.p = ok
	}
	return c, nil
}

// CanMake reports whether this member may make a shared board and a private one.
func (s *Service) CanMake(ctx context.Context, a Actor) (shared, private bool, err error) {
	c, err := s.can(ctx, a)
	return c.shared, c.personal, err
}

// Boards lists the boards this member may read, oldest first.
func (s *Service) Boards(ctx context.Context, a Actor) ([]Board, error) {
	recs, err := s.Records.List(ctx, a, Family)
	if err != nil {
		return nil, err
	}
	c, err := s.can(ctx, a)
	if err != nil {
		return nil, err
	}
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return nil, err
	}
	var out []Board
	for i := len(recs) - 1; i >= 0; i-- {
		if str(recs[i].Payload, "kind") == kindBoard {
			b := boardOf(recs[i])
			b.CanPost = (b.Private && c.personal) || (!b.Private && c.shared)
			b.CanRemove = (b.Owner == me && c.own) || c.others
			out = append(out, b)
		}
	}
	return out, nil
}

func (s *Service) board(ctx context.Context, a Actor, id string) (Board, records.Record, error) {
	r, err := s.Records.Get(ctx, a, id)
	if err != nil || r.Family != Family || str(r.Payload, "kind") != kindBoard {
		return Board{}, records.Record{}, ErrNotFound
	}
	return boardOf(r), r, nil
}

// DeleteBoard moves a board to the recycle bin. Only its maker, or someone
// allowed to remove shared items, can. Its notices go out of view with it.
func (s *Service) DeleteBoard(ctx context.Context, a Actor, id string) error {
	if _, _, err := s.board(ctx, a, id); err != nil {
		return err
	}
	return s.Records.Delete(ctx, a, id)
}

// CreateNotice posts a notice on a board. The notice takes the board's
// audience, so it is readable by exactly the people who can read the board.
func (s *Service) CreateNotice(ctx context.Context, a Actor, in NoticeInput) (Notice, error) {
	title, text := strings.TrimSpace(in.Title), strings.TrimSpace(in.Text)
	if chars(title) > MaxTitleLength || text == "" || chars(text) > MaxTextLength {
		return Notice{}, fmt.Errorf("%w: write 1 to %d characters, with a title of up to %d", ErrBad, MaxTextLength, MaxTitleLength)
	}
	pr := in.Priority
	if pr == "" {
		pr = PriorityNormal
	}
	if _, ok := rank[pr]; !ok {
		return Notice{}, fmt.Errorf("%w: priority is urgent, normal or low", ErrBad)
	}
	if in.Expires != "" {
		t, err := time.Parse(time.RFC3339, in.Expires)
		if err != nil || !t.After(s.now()) {
			return Notice{}, fmt.Errorf("%w: an expiry must be a time in the future", ErrBad)
		}
	}
	if in.AckDeadline != "" {
		t, err := time.Parse(time.RFC3339, in.AckDeadline)
		if !in.Required || err != nil || !t.After(s.now()) {
			return Notice{}, fmt.Errorf("%w: an acknowledgement deadline needs required reading and a time in the future", ErrBad)
		}
	}
	if in.Event != "" {
		if in.Expires != "" || (in.EventAt != "start" && in.EventAt != "end") || in.EventOffset < -43200 || in.EventOffset > 43200 {
			return Notice{}, fmt.Errorf("%w: a notice linked to an event expires with it, at its start or end, up to 30 days either side, and takes no expiry of its own", ErrBad)
		}
		if s.Events == nil {
			return Notice{}, fmt.Errorf("%w: events cannot be linked here", ErrBad)
		}
		if ok, err := s.Events.EventVisible(ctx, a, in.Event); err != nil {
			return Notice{}, err
		} else if !ok {
			return Notice{}, fmt.Errorf("%w: choose an event you can see", ErrBad)
		}
	} else if in.EventAt != "" || in.EventOffset != 0 {
		return Notice{}, fmt.Errorf("%w: name the event first", ErrBad)
	}
	if in.ChangeID == "" {
		return Notice{}, fmt.Errorf("%w: a change id is required", ErrBad)
	}
	b, _, err := s.board(ctx, a, in.BoardID)
	if err != nil {
		return Notice{}, err
	}
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return Notice{}, err
	}
	boardClass := records.ClassShared
	if b.Private {
		boardClass = records.ClassPrivate
	}
	class, aud := records.FollowAudience(b.Owner, boardClass, b.Audience, me)
	res, err := s.Records.Create(ctx, a, records.CreateInput{Family: Family, Schema: 1, Class: class, Audience: aud, ChangeID: in.ChangeID,
		Payload: map[string]any{"kind": kindNotice, "board": b.ID, "title": title, "text": text, "priority": pr, "pinned": in.Pinned, "expires": in.Expires, "required": in.Required, "ackDeadline": in.AckDeadline, "event": in.Event, "eventAt": in.EventAt, "eventOffset": in.EventOffset}})
	if err != nil {
		return Notice{}, err
	}
	n := noticeOf(res.Record)
	n.CanRemove = true // the author may always remove their own notice
	if in.Notify {
		s.tellAboutNew(ctx, a, n)
	}
	return n, nil
}

// TakenDownFor is how long a removed notice can still be put back.
const TakenDownFor = 30 * 24 * time.Hour

// TakenDown lists the notices of a board that were taken down in the last 30 days and that this member may
// put back: their own, or anyone's for a Group Admin. Newest first.
func (s *Service) TakenDown(ctx context.Context, a Actor, boardID string) ([]Notice, error) {
	if _, _, err := s.board(ctx, a, boardID); err != nil {
		return nil, err
	}
	bin, err := s.Records.RecycleBin(ctx, a)
	if err != nil {
		return nil, err
	}
	cutoff := s.now().Add(-TakenDownFor)
	out := []Notice{}
	for _, d := range bin {
		if d.Family != Family || d.DeletedAt.Before(cutoff) {
			continue
		}
		r, err := s.Records.GetDeleted(ctx, a, d.ID)
		if err != nil || str(r.Payload, "kind") != kindNotice || str(r.Payload, "board") != boardID {
			continue
		}
		n := noticeOf(r)
		n.CanRemove = true
		out = append(out, n)
		if len(out) == 100 {
			break
		}
	}
	return out, nil
}

// PutBack takes a notice that was taken down within the last 30 days back onto its board.
func (s *Service) PutBack(ctx context.Context, a Actor, id string) error {
	r, err := s.Records.GetDeleted(ctx, a, id)
	if err != nil || r.Family != Family || str(r.Payload, "kind") != kindNotice {
		return ErrNotFound
	}
	bin, err := s.Records.RecycleBin(ctx, a)
	if err != nil {
		return err
	}
	for _, d := range bin {
		if d.ID == id && !d.DeletedAt.Before(s.now().Add(-TakenDownFor)) {
			return s.Records.Restore(ctx, a, id)
		}
	}
	return ErrNotFound
}

// Notices lists a board's notices this member may read: pinned first, then by
// priority, then newest first. An expired notice is left out; it stays stored.
func (s *Service) Notices(ctx context.Context, a Actor, boardID string) ([]Notice, error) {
	return s.list(ctx, a, boardID, false)
}

// MaxArchive is how many archived notices one ask returns.
const MaxArchive = 100

// Archived lists the notices on a board that have expired, newest first, for the members who may read
// them. Expiring never deletes a notice, so this is where it can still be read. A notice whose linked
// event was removed is left out, as it is from the live list.
func (s *Service) Archived(ctx context.Context, a Actor, boardID string) ([]Notice, error) {
	return s.list(ctx, a, boardID, true)
}

func (s *Service) list(ctx context.Context, a Actor, boardID string, archived bool) ([]Notice, error) {
	if _, _, err := s.board(ctx, a, boardID); err != nil {
		return nil, err
	}
	recs, err := s.Records.List(ctx, a, Family)
	if err != nil {
		return nil, err
	}
	now := s.now()
	c, err := s.can(ctx, a)
	if err != nil {
		return nil, err
	}
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return nil, err
	}
	// Acknowledgements this member can read: their own, and everyone's on notices they wrote.
	acks := map[string][]string{}
	mine := map[string]bool{}
	sort.SliceStable(recs, func(i, j int) bool { return recs[i].CreatedAt.Before(recs[j].CreatedAt) })
	for _, r := range recs {
		if str(r.Payload, "kind") == kindAck {
			n := str(r.Payload, "notice")
			acks[n] = append(acks[n], r.CreatedBy)
			if r.CreatedBy == me {
				mine[n] = true
			}
		}
	}
	var out []Notice
	for _, r := range recs {
		if str(r.Payload, "kind") != kindNotice || str(r.Payload, "board") != boardID {
			continue
		}
		n := noticeOf(r)
		n.CanRemove = (n.Author == me && c.own) || c.others
		n.Acknowledged = mine[n.ID]
		if n.Required && n.Author == me {
			n.AcknowledgedBy = acks[n.ID]
		}
		if gone := s.applyEvent(ctx, a.GroupID, &n); gone {
			continue
		}
		expired := false
		if n.Expires != "" {
			if t, err := time.Parse(time.RFC3339, n.Expires); err == nil && !t.After(now) {
				expired = true
			}
		}
		if expired != archived {
			continue
		}
		out = append(out, n)
	}
	if archived {
		sort.SliceStable(out, func(i, j int) bool { return out[i].Posted.After(out[j].Posted) })
		if len(out) > MaxArchive {
			out = out[:MaxArchive]
		}
		return out, nil
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Pinned != out[j].Pinned {
			return out[i].Pinned
		}
		if rank[out[i].Priority] != rank[out[j].Priority] {
			return rank[out[i].Priority] < rank[out[j].Priority]
		}
		return out[i].Posted.After(out[j].Posted)
	})
	return out, nil
}

// DeleteNotice removes a notice. Its author can always remove it; anyone else
// needs the delete_shared permission on the board area, which Records checks.
func (s *Service) DeleteNotice(ctx context.Context, a Actor, id string) error {
	r, err := s.Records.Get(ctx, a, id)
	if err != nil || r.Family != Family || str(r.Payload, "kind") != kindNotice {
		return ErrNotFound
	}
	return s.Records.Delete(ctx, a, id)
}

// Acknowledge records that this member has read a required notice and means it.
// Only the notice's author can see who has; everyone else sees their own
// acknowledgement alone. Doing it twice changes nothing. Needs the interact
// permission. Proposed.
func (s *Service) Acknowledge(ctx context.Context, a Actor, noticeID string) error {
	r, err := s.Records.Get(ctx, a, noticeID)
	if err != nil || r.Family != Family || str(r.Payload, "kind") != kindNotice {
		return ErrNotFound
	}
	if req, _ := r.Payload["required"].(bool); !req {
		return fmt.Errorf("%w: this notice does not ask for acknowledgement", ErrBad)
	}
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return err
	}
	// Readable by the acknowledger (who owns it) and the notice's author only.
	aud := policy.Audience{Kind: policy.AudienceSelected, IDs: []string{r.OwnerID}}
	_, err = s.Records.CreateGranted(ctx, a, records.CreateInput{Family: Family, Schema: 1, Class: records.ClassShared, Audience: aud,
		Payload: map[string]any{"kind": kindAck, "notice": noticeID}, ChangeID: "ack:" + noticeID + ":" + me}, "interact")
	return err
}

// CanInteract reports whether this member may acknowledge notices.
func (s *Service) CanInteract(ctx context.Context, a Actor) (bool, error) {
	return s.Records.Allowed(ctx, a, Family, "interact")
}

// ScreenBoards lists the boards a shared screen may show: boards shared with the
// whole group. It runs with no account, so the caller must already have checked
// that the screen may show the Bulletin Board.
func (s *Service) ScreenBoards(ctx context.Context, groupID string) ([]Board, error) {
	recs, err := s.Records.ListUnfiltered(ctx, groupID, Family)
	if err != nil {
		return nil, err
	}
	var out []Board
	for i := len(recs) - 1; i >= 0; i-- {
		if str(recs[i].Payload, "kind") != kindBoard || recs[i].Class == records.ClassPrivate || recs[i].Audience.Kind != policy.AudienceEveryone {
			continue
		}
		b := boardOf(recs[i])
		b.Owner = ""
		out = append(out, b)
	}
	return out, nil
}

// ScreenNotices lists the notices on one board shared with the whole group, as a
// wall may show them: no author, no acknowledgements, nothing to remove. Expired
// notices are left out, and pinned and urgent ones come first.
func (s *Service) ScreenNotices(ctx context.Context, groupID, boardID string) ([]Notice, error) {
	recs, err := s.Records.ListUnfiltered(ctx, groupID, Family)
	if err != nil {
		return nil, err
	}
	shared := false
	for _, r := range recs {
		if r.ID == boardID && str(r.Payload, "kind") == kindBoard && r.Class != records.ClassPrivate && r.Audience.Kind == policy.AudienceEveryone {
			shared = true
		}
	}
	if !shared {
		return nil, ErrNotFound
	}
	now := s.now()
	var out []Notice
	for _, r := range recs {
		if str(r.Payload, "kind") != kindNotice || str(r.Payload, "board") != boardID {
			continue
		}
		n := noticeOf(r)
		if gone := s.applyEvent(ctx, groupID, &n); gone {
			continue
		}
		if n.Expires != "" {
			if t, err := time.Parse(time.RFC3339, n.Expires); err == nil && !t.After(now) {
				continue
			}
		}
		n.Author, n.Required = "", false
		out = append(out, n)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Pinned != out[j].Pinned {
			return out[i].Pinned
		}
		if rank[out[i].Priority] != rank[out[j].Priority] {
			return rank[out[i].Priority] < rank[out[j].Priority]
		}
		return out[i].Posted.After(out[j].Posted)
	})
	return out, nil
}

// ScreenAnnouncements lists what should break into a shared screen: notices on boards
// shared with the whole group that are urgent or marked required reading, not yet
// expired, urgent first and then newest first. Showing one never counts as
// acknowledging it, and nothing about who wrote it or who acknowledged it is
// included. It runs with no account, so the caller must already have checked that
// the screen may show the Bulletin Board.
func (s *Service) ScreenAnnouncements(ctx context.Context, groupID string) ([]Notice, error) {
	boards, err := s.ScreenBoards(ctx, groupID)
	if err != nil {
		return nil, err
	}
	var out []Notice
	for _, b := range boards {
		ns, err := s.ScreenNotices(ctx, groupID, b.ID)
		if err != nil {
			return nil, err
		}
		for _, n := range ns {
			// ScreenNotices blanks Required, so read it from the record again.
			r, err := s.Records.GetUnfiltered(ctx, groupID, n.ID)
			if err != nil {
				continue
			}
			required, _ := r.Payload["required"].(bool)
			if required || n.Priority == PriorityUrgent {
				n.Required = required
				out = append(out, n)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if (out[i].Priority == PriorityUrgent) != (out[j].Priority == PriorityUrgent) {
			return out[i].Priority == PriorityUrgent
		}
		return out[i].Posted.After(out[j].Posted)
	})
	return out, nil
}

// applyEvent sets a linked notice's expiry from its event as the event is now, so rescheduling
// moves it, and reports true when the event is gone (removed, or no occurrence left): the notice is
// then no longer shown but stays stored, so nothing is deleted. A calendar that cannot be asked
// leaves the notice showing.
func (s *Service) applyEvent(ctx context.Context, groupID string, n *Notice) bool {
	if n.Event == "" || s.Events == nil {
		return false
	}
	start, end, gone, err := s.Events.EventWindow(ctx, groupID, n.Event, n.Posted)
	if err != nil {
		return false
	}
	if gone {
		return true
	}
	at := start
	if n.EventAt == "end" {
		at = end
	}
	n.Expires = at.Add(time.Duration(n.EventOffset) * time.Minute).UTC().Format(time.RFC3339)
	return false
}
