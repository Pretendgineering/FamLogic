package vault

import (
	"context"
	"fmt"
	"strings"

	"github.com/pretendgineering/famlogic/server/internal/meetings"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Meetings mirrors shared meetings. The note shows the agenda and the minutes; the
// minutes are the one part written from outside (Proposed): topics, jobs, the
// date, the chair and the state are changed in the app, where who may run a
// meeting, who may take a job and the one-task-per-job rule live.
type Meetings struct {
	Records *records.Service
	Service *meetings.Service
}

func (m *Meetings) Folder() string { return "Meetings" }

func (m *Meetings) Items(ctx context.Context, group string) ([]Item, error) {
	list, err := m.Records.ListUnfiltered(ctx, group, meetings.Family)
	if err != nil {
		return nil, err
	}
	var out []Item
	for _, r := range list {
		mt, ok := meetings.ForNote(r)
		if !ok || !eligible(r) {
			continue
		}
		out = append(out, meetingItem(mt, r))
	}
	return out, nil
}

func meetingItem(mt meetings.Meeting, r records.Record) Item {
	nul := func(s string) any {
		if s == "" {
			return nil
		}
		return s
	}
	meta := Meta{
		{"schema", 1}, {"type", "meeting"}, {"famlogic_id", mt.ID}, {"group_id", r.GroupID}, {"owner_id", mt.Organizer},
		{"visibility", "everyone"}, {"revision", mt.Revision}, {"state", mt.State}, {"scheduled", nul(mt.Scheduled)}, {"chair", nul(mt.Chair)},
	}
	var b strings.Builder
	b.WriteString("# " + oneLine(mt.Title) + "\n")
	for _, it := range mt.Items {
		b.WriteString("\n## " + oneLine(it.Title) + "\n")
		if strings.TrimSpace(it.Text) != "" {
			b.WriteString("\n" + strings.TrimSpace(it.Text) + "\n")
		}
		for _, j := range it.Jobs {
			mark := " "
			if j.Task {
				mark = "x"
			}
			fmt.Fprintf(&b, "- [%s] %s\n", mark, oneLine(j.Text))
		}
	}
	b.WriteString("\n" + minutesHeading + "\n")
	if strings.TrimSpace(mt.Minutes) != "" {
		b.WriteString("\n" + strings.TrimSpace(mt.Minutes) + "\n")
	}
	return Item{ID: mt.ID, Revision: mt.Revision, Title: mt.Title, Meta: meta, Body: b.String()}
}

const minutesHeading = "## Minutes"

// minutesOf is what is written under the last "## Minutes" line, or false when the
// note has no such line (a note without it never changes the minutes).
func minutesOf(body string) (string, bool) {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	i := strings.LastIndex("\n"+body, "\n"+minutesHeading+"\n")
	if i < 0 {
		if strings.HasSuffix(body, "\n"+minutesHeading) {
			return "", true
		}
		return "", false
	}
	return strings.TrimSpace(body[i+len(minutesHeading)+1:]), true
}

var meetingReadOnly = []string{"schema", "type", "group_id", "owner_id", "visibility", "state", "scheduled", "chair"}

func (m *Meetings) Apply(ctx context.Context, editor records.Actor, id string, base int, written, note Note, changeID string) ([]string, error) {
	cur, err := m.Service.Get(ctx, editor, id)
	if err != nil {
		return nil, fmt.Errorf("the vault editor may not change this meeting: %w", err)
	}
	var ignored []string
	for _, k := range meetingReadOnly {
		if k == "group_id" {
			continue
		}
		have, ok := note.Meta.Get(k)
		was, _ := written.Meta.Get(k)
		if ok && !same(have, was) {
			ignored = append(ignored, k)
		}
	}
	wasMin, _ := minutesOf(written.Body)
	nowMin, ok := minutesOf(note.Body)
	// Anything else written outside the minutes is left alone, and said so.
	if strings.TrimSpace(stripMinutes(note.Body)) != strings.TrimSpace(stripMinutes(written.Body)) {
		ignored = append(ignored, "topics and jobs")
	}
	if ok && nowMin != wasMin && cur.Minutes == wasMin {
		if _, err := m.Service.Update(ctx, editor, id, base, meetings.Edit{Minutes: &nowMin}, changeID); err != nil {
			return nil, err
		}
	} else if ok && nowMin != wasMin {
		// The minutes changed in the app too since the note was written: keep both.
		return nil, fmt.Errorf("the minutes were also changed in the app; keeping both versions for review")
	}
	return uniqStrings(ignored), nil
}

func stripMinutes(body string) string {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	if i := strings.LastIndex("\n"+body, "\n"+minutesHeading); i >= 0 {
		if i == 0 {
			return ""
		}
		return body[:i-1]
	}
	return body
}
