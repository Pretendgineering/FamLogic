package feed

import (
	"errors"
	"testing"
	"time"
)

func TestMemoriesShowEarlierYearsOnThisDayAndFollowTheReadersChoices(t *testing.T) {
	f, ctx := newFx(t)
	post := func(who string, at time.Time, text string) Post {
		*f.now = at
		a := f.robin
		if who == "jules" {
			a = f.jules
		}
		p, err := f.c.CreatePost(ctx, a, PostInput{Text: text, ChangeID: text})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	old := post("robin", time.Date(2024, 12, 23, 12, 0, 0, 0, time.UTC), "Two years ago")
	last := post("jules", time.Date(2025, 12, 23, 9, 0, 0, 0, time.UTC), "Last year")
	post("robin", time.Date(2025, 12, 24, 9, 0, 0, 0, time.UTC), "The next day")
	late := post("robin", time.Date(2023, 12, 23, 23, 30, 0, 0, time.UTC), "Late in the evening")
	post("robin", time.Date(2026, 12, 23, 8, 0, 0, 0, time.UTC), "This year")
	*f.now = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

	m, err := f.c.Memories(ctx, f.casey, "2026-12-23", "")
	if err != nil || !m.Enabled || len(m.Posts) != 3 || m.Posts[0].ID != last.ID || m.Posts[1].ID != old.ID || m.Posts[2].ID != late.ID {
		t.Fatalf("a child reads the same Memories, newest year first: %+v %v", m, err)
	}
	// The reader's own day, not the server's: a noon and a late post are both on the next day in Auckland.
	if m, _ := f.c.Memories(ctx, f.casey, "2026-12-23", "Pacific/Auckland"); len(m.Posts) != 1 {
		t.Fatalf("time zone: %+v", m.Posts)
	}
	if _, err := f.c.Memories(ctx, f.casey, "2026-12-23", "Nowhere/Land"); !errors.Is(err, ErrBad) {
		t.Fatalf("%v", err)
	}
	if _, err := f.c.Memories(ctx, f.casey, "yesterday", ""); !errors.Is(err, ErrBad) {
		t.Fatalf("%v", err)
	}
	// Hiding one post changes only the person who hid it.
	if _, err := f.c.SetMemorySettings(ctx, f.casey, MemorySettings{Enabled: true, HiddenPosts: []string{old.ID}}); err != nil {
		t.Fatal(err)
	}
	if m, _ := f.c.Memories(ctx, f.casey, "2026-12-23", ""); len(m.Posts) != 2 {
		t.Fatalf("hidden post: %+v", m.Posts)
	}
	if m, _ := f.c.Memories(ctx, f.robin, "2026-12-23", ""); len(m.Posts) != 3 {
		t.Fatalf("another person's Memories changed: %+v", m.Posts)
	}
	// Hiding a person, then a day.
	set, err := f.c.SetMemorySettings(ctx, f.casey, MemorySettings{Enabled: true, HiddenPeople: []string{f.julesMem}})
	if err != nil || len(set.HiddenPosts) != 0 || len(set.HiddenPeople) != 1 {
		t.Fatalf("%+v %v", set, err)
	}
	if m, _ := f.c.Memories(ctx, f.casey, "2026-12-23", ""); len(m.Posts) != 2 || m.Posts[0].ID != old.ID {
		t.Fatalf("hidden person: %+v", m.Posts)
	}
	f.c.SetMemorySettings(ctx, f.casey, MemorySettings{Enabled: true, HiddenDates: []string{"12-23"}})
	if m, _ := f.c.Memories(ctx, f.casey, "2026-12-23", ""); len(m.Posts) != 0 {
		t.Fatalf("hidden day: %+v", m.Posts)
	}
	// Off means none, and the choices are kept for when it is switched on again.
	f.c.SetMemorySettings(ctx, f.casey, MemorySettings{Enabled: false, HiddenDates: []string{"01-01"}})
	if m, _ := f.c.Memories(ctx, f.casey, "2026-12-23", ""); m.Enabled || len(m.Posts) != 0 {
		t.Fatalf("off: %+v", m)
	}
	if s, _ := f.c.MemorySettings(ctx, f.casey); s.Enabled || len(s.HiddenDates) != 1 {
		t.Fatalf("%+v", s)
	}
	for _, bad := range []MemorySettings{{HiddenDates: []string{"13-40"}}, {HiddenPosts: []string{"a b"}}, {HiddenPeople: []string{""}}} {
		if _, err := f.c.SetMemorySettings(ctx, f.casey, bad); !errors.Is(err, ErrBad) {
			t.Fatalf("%+v: %v", bad, err)
		}
	}
	// A post that was removed, or that expired, is not a memory.
	f.c.SetMemorySettings(ctx, f.casey, MemorySettings{Enabled: true})
	if err := f.c.DeletePost(ctx, f.robin, old.ID); err != nil {
		t.Fatal(err)
	}
	if m, _ := f.c.Memories(ctx, f.casey, "2026-12-23", ""); len(m.Posts) != 2 {
		t.Fatalf("removed: %+v", m.Posts)
	}
}
