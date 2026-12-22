package vault

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
)

// Tasks mirrors shared tasks and checklists. Eligible: shared with everyone in
// the group (Proposed: tasks shared with chosen people are not mirrored yet,
// because a note has no way to hold who may read it).
type Tasks struct {
	Records *records.Service
	Service *tasks.Service
	Now     func() time.Time
}

func (t *Tasks) Folder() string { return "Tasks" }

func eligible(r records.Record) bool {
	return r.Class == records.ClassShared && r.Audience.Kind == policy.AudienceEveryone && !r.Deleted
}

var itemLine = regexp.MustCompile(`^- \[([ xX])\] (.*?)(?: <!--([A-Za-z0-9_-]+)-->)?\s*$`)

func (t *Tasks) Items(ctx context.Context, group string) ([]Item, error) {
	list, err := t.Records.ListUnfiltered(ctx, group, tasks.Family)
	if err != nil {
		return nil, err
	}
	var out []Item
	for _, r := range list {
		if !eligible(r) {
			continue
		}
		out = append(out, taskItem(tasks.FromRecord(r), r))
	}
	return out, nil
}

func taskItem(k tasks.Task, r records.Record) Item {
	rule := any(nil)
	if k.Recurrence != nil && k.Recurrence.Rule != "" {
		rule = k.Recurrence.Rule
	}
	assignees := k.Assignees
	if assignees == nil {
		assignees = []string{}
	}
	nul := func(s string) any {
		if s == "" {
			return nil
		}
		return s
	}
	meta := Meta{
		{"schema", 1}, {"type", "task"}, {"famlogic_id", k.ID}, {"group_id", r.GroupID}, {"owner_id", k.Owner},
		{"visibility", "everyone"}, {"revision", k.Revision}, {"kind", k.Kind}, {"status", k.Status},
		{"priority", k.Priority}, {"start", nul(k.Start)}, {"due", nul(k.Due)}, {"assignees", assignees}, {"repeat", rule},
	}
	var b strings.Builder
	b.WriteString("# " + oneLine(k.Title) + "\n")
	if strings.TrimSpace(k.Notes) != "" {
		b.WriteString("\n" + strings.TrimSpace(k.Notes) + "\n")
	}
	if len(k.Items) > 0 {
		b.WriteString("\n")
		for _, it := range k.Items {
			mark := " "
			if it.Done {
				mark = "x"
			}
			fmt.Fprintf(&b, "- [%s] %s <!--%s-->\n", mark, oneLine(it.Text), it.ID)
		}
	}
	return Item{ID: k.ID, Revision: k.Revision, Title: k.Title, Meta: meta, Body: b.String()}
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// readOnly lists the lines a note shows but never changes. A different value on
// disk is reported, not applied: ownership, audience, assignment, progress and
// the repeat rule are changed in the app, where their rules live.
var readOnly = []string{"schema", "type", "group_id", "owner_id", "visibility", "kind", "status", "assignees", "repeat"}

func same(a, b any) bool { return fmt.Sprint(a) == fmt.Sprint(b) }

func (t *Tasks) Apply(ctx context.Context, editor records.Actor, id string, base int, written, note Note, changeID string) ([]string, error) {
	cur, err := t.Service.Get(ctx, editor, id)
	if err != nil {
		return nil, fmt.Errorf("the vault editor may not change this task: %w", err)
	}
	// The change is what the person did to the note, not the note itself: read
	// from the note as it was written, so a newer change in the app is kept.
	var ignored []string
	for _, k := range readOnly {
		if k == "group_id" {
			continue // checked by the engine
		}
		have, ok := note.Meta.Get(k)
		was, _ := written.Meta.Get(k)
		if ok && !same(have, was) {
			ignored = append(ignored, k)
		}
	}
	in := tasks.EditInput{}
	changed := false
	for _, k := range []string{"priority", "start", "due"} {
		v, ok := note.Meta.Get(k)
		if !ok {
			continue
		}
		s := ""
		if v != nil {
			s = fmt.Sprint(v)
		}
		old, _ := written.Meta.Get(k)
		oldS := ""
		if old != nil {
			oldS = fmt.Sprint(old)
		}
		if s == oldS {
			continue
		}
		changed = true
		switch k {
		case "priority":
			in.Priority = &s
		case "start":
			in.Start = &s
		case "due":
			in.Due = &s
		}
	}

	wTitle, wNotes, wLines, err := parseTaskBody(written.Body)
	if err != nil {
		return nil, err
	}
	title, notes, lines, err := parseTaskBody(note.Body)
	if err != nil {
		return nil, err
	}
	if title != wTitle {
		changed = true
		in.Title = &title
	}
	if strings.TrimSpace(notes) != strings.TrimSpace(wNotes) {
		changed = true
		in.Notes = &notes
	}
	wasByID := map[string]bodyItem{}
	for _, l := range wLines {
		wasByID[l.id] = l
	}
	nowIDs := map[string]bool{}
	edits := map[string]string{}
	var added []bodyItem
	for _, l := range lines {
		w, known := wasByID[l.id]
		if l.id != "" && known && !nowIDs[l.id] {
			nowIDs[l.id] = true
			if l.done != w.done {
				ignored = append(ignored, "progress ticks")
			}
			if l.text != w.text {
				edits[l.id] = l.text
			}
			continue
		}
		if l.done {
			ignored = append(ignored, "progress ticks")
		}
		added = append(added, l)
	}
	next := make([]tasks.Item, 0, len(cur.Items)+len(added))
	itemsChanged := false
	for _, it := range cur.Items {
		if _, was := wasByID[it.ID]; was && !nowIDs[it.ID] {
			itemsChanged = true // taken out of the note
			continue
		}
		if txt, ok := edits[it.ID]; ok {
			it.Text = txt
			itemsChanged = true
		}
		next = append(next, it)
	}
	for _, l := range added {
		next = append(next, tasks.Item{ID: ids.New("ti", t.now()), Text: l.text})
		itemsChanged = true
	}
	if itemsChanged {
		changed = true
		in.Items = &next
	}
	ignored = uniqStrings(ignored)
	if !changed {
		return ignored, nil
	}
	if _, err := t.Service.Edit(ctx, editor, id, base, in, changeID); err != nil {
		return nil, err
	}
	return ignored, nil
}

func (t *Tasks) now() time.Time {
	if t.Now != nil {
		return t.Now()
	}
	return time.Now()
}

type bodyItem struct {
	id, text string
	done     bool
}

// parseTaskBody reads "# Title", free notes, and "- [ ] item <!--id-->" lines.
// Everything that is not an item line below the title is notes, wherever it sits.
func parseTaskBody(body string) (title, notes string, items []bodyItem, err error) {
	var n []string
	haveTitle := false
	for _, line := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		if !haveTitle && strings.HasPrefix(line, "# ") {
			title = strings.TrimSpace(line[2:])
			haveTitle = true
			continue
		}
		if m := itemLine.FindStringSubmatch(line); m != nil {
			text := strings.TrimSpace(m[2])
			if text == "" {
				continue
			}
			items = append(items, bodyItem{id: m[3], text: text, done: m[1] != " "})
			continue
		}
		n = append(n, line)
	}
	if !haveTitle || title == "" {
		return "", "", nil, fmt.Errorf("the note needs a first line like \"# Title\"")
	}
	if len(items) > 500 {
		return "", "", nil, fmt.Errorf("a checklist holds at most 500 items, this has %s", strconv.Itoa(len(items)))
	}
	return title, strings.TrimSpace(strings.Join(n, "\n")), items, nil
}

func uniqStrings(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
