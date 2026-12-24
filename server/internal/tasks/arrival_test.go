package tasks

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/records"
)

func TestATaskTiedToAPlaceRemindsOnArrivalWhileOpenAtMostEveryHalfHour(t *testing.T) {
	f, ctx := newFx(t)
	log := &noticeLog{}
	f.t.Notify = log
	known := map[string]bool{"pl_pharmacy": true}
	f.t.PlaceKnown = func(_ context.Context, _ records.Actor, p string) bool { return known[p] }
	if _, err := f.t.Create(ctx, f.robin, CreateInput{Title: "Nope", PlaceID: "pl_hidden", ChangeID: "p0"}); !errors.Is(err, ErrBad) {
		t.Fatalf("a place the person cannot see is refused: %v", err)
	}
	tk, err := f.t.Create(ctx, f.robin, CreateInput{Title: "Collect the prescription", PlaceID: "pl_pharmacy", Assignees: []string{f.robinMem, f.caseyMem}, ChangeID: "p1"})
	if err != nil || tk.PlaceID != "pl_pharmacy" {
		t.Fatalf("%+v %v", tk, err)
	}
	if n, _ := f.t.Arrived(ctx, f.group, "acc_robin", "pl_other"); n != 0 {
		t.Fatalf("a different place says nothing: %d", n)
	}
	if n, err := f.t.Arrived(ctx, f.group, "acc_robin", "pl_pharmacy"); err != nil || n != 1 || log.got[0].AccountID != "acc_robin" || log.got[0].RecordRef != tk.ID {
		t.Fatalf("arriving reminds the person it is for: %d %v %+v", n, err, log.got)
	}
	// Standing at the edge: the same person is not told again inside half an hour, and Casey is told separately.
	*f.now = f.now.Add(10 * time.Minute)
	if n, _ := f.t.Arrived(ctx, f.group, "acc_robin", "pl_pharmacy"); n != 0 {
		t.Fatalf("not twice in half an hour: %d", n)
	}
	if n, _ := f.t.Arrived(ctx, f.group, "acc_casey", "pl_pharmacy"); n != 1 {
		t.Fatalf("each person has their own half hour: %d", n)
	}
	*f.now = f.now.Add(25 * time.Minute)
	if n, _ := f.t.Arrived(ctx, f.group, "acc_robin", "pl_pharmacy"); n != 1 {
		t.Fatalf("after half an hour it reminds again while it is still to do: %d", n)
	}
	// Someone it is not for is never told.
	if n, _ := f.t.Arrived(ctx, f.group, "acc_jules", "pl_pharmacy"); n != 0 {
		t.Fatalf("someone it is not assigned to hears nothing: %d", n)
	}
	// Finishing it ends the reminders.
	if _, err := f.t.Complete(ctx, f.robin, tk.ID, tk.Revision, "p2"); err != nil {
		t.Fatalf("complete: %v", err)
	}
	*f.now = f.now.Add(time.Hour)
	if n, _ := f.t.Arrived(ctx, f.group, "acc_robin", "pl_pharmacy"); n != 0 {
		t.Fatalf("a finished task never reminds: %d", n)
	}
	// The place can be taken off with an empty string.
	tk2, _ := f.t.Create(ctx, f.robin, CreateInput{Title: "Post the card", PlaceID: "pl_pharmacy", ChangeID: "p3"})
	empty := ""
	if got, err := f.t.Edit(ctx, f.robin, tk2.ID, tk2.Revision, EditInput{PlaceID: &empty}, "p4"); err != nil || got.PlaceID != "" {
		t.Fatalf("taking it off its place: %+v %v", got, err)
	}
}

func TestAChecklistLinkedToAPlaceIsOfferedOnArrivalNotMade(t *testing.T) {
	f, ctx := newFx(t)
	log := &noticeLog{}
	f.t.Notify = log
	f.t.PlaceKnown = func(_ context.Context, _ records.Actor, p string) bool { return p == "pl_pool" }
	if _, err := f.t.CreateTemplate(ctx, f.robin, TemplateInput{Name: "Swim kit", Items: []string{"Towel"}, Links: []Link{{Kind: LinkArrival, Value: "pl_hidden"}}}); !errors.Is(err, ErrBad) {
		t.Fatalf("a place the person cannot see cannot be linked: %v", err)
	}
	tpl, err := f.t.CreateTemplate(ctx, f.robin, TemplateInput{Name: "Swim kit", Items: []string{"Towel", "Goggles"}, Links: []Link{{Kind: LinkArrival, Value: "pl_pool"}}})
	if err != nil {
		t.Fatal(err)
	}
	before, err := f.t.List(ctx, f.casey, "checklists")
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := f.t.Arrived(ctx, f.group, "acc_casey", "pl_elsewhere"); n != 0 {
		t.Fatalf("another place says nothing: %d", n)
	}
	if n, err := f.t.Arrived(ctx, f.group, "acc_casey", "pl_pool"); err != nil || n != 1 || log.got[len(log.got)-1].RecordRef != tpl.ID {
		t.Fatalf("arriving offers the checklist: %d %v %+v", n, err, log.got)
	}
	after, err := f.t.List(ctx, f.casey, "checklists")
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(before) {
		t.Fatalf("nothing is made until the person starts it: %d then %d", len(before), len(after))
	}
	*f.now = f.now.Add(10 * time.Minute)
	if n, _ := f.t.Arrived(ctx, f.group, "acc_casey", "pl_pool"); n != 0 {
		t.Fatalf("not twice in half an hour: %d", n)
	}
	*f.now = f.now.Add(25 * time.Minute)
	if n, _ := f.t.Arrived(ctx, f.group, "acc_casey", "pl_pool"); n != 1 {
		t.Fatalf("again after half an hour: %d", n)
	}
	if err := f.t.RetireTemplate(ctx, f.robin, tpl.ID); err != nil {
		t.Fatal(err)
	}
	*f.now = f.now.Add(time.Hour)
	if n, _ := f.t.Arrived(ctx, f.group, "acc_casey", "pl_pool"); n != 0 {
		t.Fatalf("a retired template is not offered: %d", n)
	}
}
