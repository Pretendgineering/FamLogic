package tasks

import (
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

func str(m map[string]any, k string) string { v, _ := m[k].(string); return v }

func strs(m map[string]any, k string) []string {
	var out []string
	if l, ok := m[k].([]any); ok {
		for _, x := range l {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
	}
	return out
}

func fromRecord(r records.Record) Task {
	p := r.Payload
	t := Task{ID: r.ID, Revision: r.Revision, Title: str(p, "title"), Notes: str(p, "notes"), Priority: str(p, "priority"), Status: str(p, "status"),
		Start: str(p, "start"), Due: str(p, "due"), Assignees: strs(p, "assignees"), Prerequisites: strs(p, "prerequisites"), Reminders: ints(p, "reminders"), OnlyKinds: strs(p, "onlyKinds"), ExceptKinds: strs(p, "exceptKinds"), PlaceID: str(p, "placeId"), Owner: r.OwnerID,
		Private: r.Class == records.ClassPrivate, Audience: r.Audience, CompletedAt: str(p, "completed_at"), CompletedBy: str(p, "completed_by"),
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
	if t.Private {
		t.Audience = policy.Audience{Kind: policy.AudiencePrivate}
	}
	if l, ok := p["items"].([]any); ok {
		for _, x := range l {
			if m, ok := x.(map[string]any); ok {
				d, _ := m["done"].(bool)
				t.Items = append(t.Items, Item{ID: str(m, "id"), Text: str(m, "text"), Done: d, By: str(m, "by"), At: str(m, "at"), Via: str(m, "via")})
			}
		}
	}
	if m, ok := p["recurrence"].(map[string]any); ok && str(m, "rule") != "" {
		t.Recurrence = &Recurrence{Rule: str(m, "rule")}
	}
	if l, ok := p["history"].([]any); ok {
		for _, x := range l {
			if m, ok := x.(map[string]any); ok {
				t.History = append(t.History, Entry{At: str(m, "at"), By: str(m, "by"), Action: str(m, "action"), Note: str(m, "note"), Via: str(m, "via")})
			}
		}
	}
	t.Kind = KindOf(t.Recurrence != nil, len(t.Items))
	return t
}

func historyAny(e Entry) map[string]any {
	m := map[string]any{"at": e.At, "by": e.By, "action": e.Action}
	if e.Note != "" {
		m["note"] = e.Note
	}
	if e.Via != "" {
		m["via"] = e.Via
	}
	return m
}

func ints(m map[string]any, k string) []int {
	var out []int
	if l, ok := m[k].([]any); ok {
		for _, x := range l {
			if f, ok := x.(float64); ok {
				out = append(out, int(f))
			} else if i, ok := x.(int); ok {
				out = append(out, i)
			}
		}
	}
	return out
}

func intsAny(in []int) []any {
	out := make([]any, 0, len(in))
	for _, i := range in {
		out = append(out, i)
	}
	return out
}
