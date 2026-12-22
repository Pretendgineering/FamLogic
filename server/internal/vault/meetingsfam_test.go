package vault

import (
	"context"
	"strings"
	"testing"

	"github.com/pretendgineering/famlogic/server/internal/meetings"
)

// DATA-01: a meeting is a note; writing under "## Minutes" changes the minutes, and a
// forged state or a rewritten topic changes nothing.
func TestMeetingNoteTakesMinutesOnly(t *testing.T) {
	f, ctx := newFx(t)
	ms := &meetings.Service{Records: f.rs, Allow: f.rs.Allow, Enabled: func(context.Context, string, string) (bool, error) { return true, nil }}
	f.e.Families = append(f.e.Families, &Meetings{Records: f.rs, Service: ms})
	if err := f.e.SetEditor(ctx, f.group, "acc_robin"); err != nil {
		t.Fatal(err)
	}
	m, err := ms.Create(ctx, f.jules, meetings.Input{Title: "Sunday meeting", Scheduled: "2027-01-03", ChangeID: "m1",
		Items: []meetings.ItemInput{{Title: "Holiday plans", Text: "Where to go"}}})
	if err != nil {
		t.Fatal(err)
	}
	f.sync(t)
	p := f.path("Meetings", "Sunday meeting.md")
	note := read(t, p)
	if !strings.Contains(note, "type: meeting") || !strings.Contains(note, "## Holiday plans") || !strings.HasSuffix(strings.TrimSpace(note), "## Minutes") {
		t.Fatalf("the note:\n%s", note)
	}
	// Minutes written outside, plus a forged state and a rewritten topic.
	edit(t, p, func(s string) string {
		s = strings.Replace(s, "state: planned", "state: ended", 1)
		s = strings.Replace(s, "Where to go", "Somewhere else", 1)
		return strings.TrimRight(s, "\n") + "\n\nWe chose the lake.\n"
	})
	if rep := f.sync(t); rep.Applied != 1 || rep.Flagged != 0 {
		t.Fatalf("pass: %+v", rep)
	}
	got, err := ms.Get(ctx, f.jules, m.ID)
	if err != nil || got.Minutes != "We chose the lake." || got.State != "planned" || got.Items[0].Text != "Where to go" {
		t.Fatalf("meeting after the edit: %+v %v", got, err)
	}
	if rep := f.sync(t); rep != (Report{}) {
		t.Fatalf("a settled pass did %+v", rep)
	}
}
