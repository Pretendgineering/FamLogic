package tasks

import (
	"errors"
	"testing"
)

// QA-CHECK: a swim-kit template is offered for a swimming event, accepting makes a new
// assigned checklist, and the template is left as it was.
func TestTemplatesOfferAndAccept(t *testing.T) {
	f, ctx := newFx(t)
	tpl, err := f.t.CreateTemplate(ctx, f.robin, TemplateInput{Name: "Swim kit", Items: []string{" Towel ", "Goggles", "Swimsuit"},
		Links: []Link{{LinkCategory, "swimming"}, {LinkSeries, "uid-swim-tuesdays"}}})
	if err != nil || tpl.Items[0] != "Towel" {
		t.Fatalf("create: %+v %v", tpl, err)
	}
	// A younger child can see templates but not make, change or retire one.
	if l, err := f.t.Templates(ctx, f.casey); err != nil || len(l) != 1 {
		t.Fatalf("a child sees the list: %v %v", l, err)
	}
	if _, err := f.t.CreateTemplate(ctx, f.casey, TemplateInput{Name: "x", Items: []string{"y"}}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("child create: %v", err)
	}
	if _, err := f.t.EditTemplate(ctx, f.casey, tpl.ID, TemplateInput{Name: "x", Items: []string{"y"}}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("child edit: %v", err)
	}
	if err := f.t.RetireTemplate(ctx, f.casey, tpl.ID); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("child retire: %v", err)
	}
	// Offers: matched by either link, once; an unrelated event gets nothing.
	if o, _ := f.t.Offers(ctx, f.jules, []Link{{LinkCategory, "swimming"}, {LinkSeries, "uid-swim-tuesdays"}}); len(o) != 1 {
		t.Fatalf("offers twice or not at all: %v", o)
	}
	if o, _ := f.t.Offers(ctx, f.jules, []Link{{LinkCategory, "football"}, {LinkCalendar, "cal_1"}}); len(o) != 0 {
		t.Fatalf("offered for nothing: %v", o)
	}
	// Accepting for another person: the adult may assign; the copy is unticked and separate.
	a1, err := f.t.Accept(ctx, f.robin, tpl.ID, AcceptInput{For: f.caseyMem, ChangeID: "acc1"})
	if err != nil || a1.Title != "Swim kit" || len(a1.Items) != 3 || a1.Items[0].Done || len(a1.Assignees) != 1 || a1.Assignees[0] != f.caseyMem {
		t.Fatalf("accept: %+v %v", a1, err)
	}
	a2, err := f.t.Accept(ctx, f.robin, tpl.ID, AcceptInput{For: f.julesMem, Title: "Swim kit for Jules", ChangeID: "acc2"})
	if err != nil || a2.ID == a1.ID || a2.Title != "Swim kit for Jules" {
		t.Fatalf("a second copy: %+v %v", a2, err)
	}
	// A child cannot assign someone else, and the template is unchanged by all of it.
	if _, err := f.t.Accept(ctx, f.casey, tpl.ID, AcceptInput{For: f.robinMem, ChangeID: "acc3"}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("child assigning: %v", err)
	}
	// Editing the template later never reaches a copy already made.
	if _, err := f.t.EditTemplate(ctx, f.robin, tpl.ID, TemplateInput{Name: "Swim kit", Items: []string{"Towel"}, Links: tpl.Links}); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.t.Get(ctx, f.robin, a1.ID); len(got.Items) != 3 {
		t.Fatalf("a copy changed with the template: %+v", got.Items)
	}
	// Retired templates are not offered or accepted.
	if err := f.t.RetireTemplate(ctx, f.robin, tpl.ID); err != nil {
		t.Fatal(err)
	}
	if o, _ := f.t.Offers(ctx, f.jules, []Link{{LinkCategory, "swimming"}}); len(o) != 0 {
		t.Fatalf("retired offered: %v", o)
	}
	if _, err := f.t.Accept(ctx, f.robin, tpl.ID, AcceptInput{ChangeID: "acc4"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("retired accept: %v", err)
	}
}

func TestTemplatesRefuseBadInput(t *testing.T) {
	f, ctx := newFx(t)
	for _, in := range []TemplateInput{
		{Name: " ", Items: []string{"a"}},
		{Name: "n"},
		{Name: "n", Items: []string{""}},
		{Name: "n", Items: []string{"a"}, Links: []Link{{"mood", "x"}}},
		{Name: "n", Items: []string{"a"}, Links: []Link{{LinkCategory, "x"}, {LinkCategory, "x"}}},
	} {
		if _, err := f.t.CreateTemplate(ctx, f.robin, in); !errors.Is(err, ErrBad) {
			t.Fatalf("%+v: %v", in, err)
		}
	}
}
