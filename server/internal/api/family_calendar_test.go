package api

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/policy"
)

func TestANewGroupStartsWithOneFamilyCalendar(t *testing.T) {
	fx := newCalFx(t)
	h := fx.h
	// The group made in the fixture was not created through the API, so it has none.
	var existing CalendarList
	_ = json.Unmarshal(do(h, "GET", fx.g+"/calendars", fx.jt.Token, nil).Body.Bytes(), &existing)
	if len(existing.Calendars) != 0 {
		t.Fatalf("an existing group gained a calendar: %+v", existing.Calendars)
	}
	// A group made through the API starts with a shared Family calendar.
	var made GroupMembership
	rec := do(h, "POST", "/v1/groups", fx.jt.Token, map[string]any{"name": "Lake", "displayName": "Jules"})
	_ = json.Unmarshal(rec.Body.Bytes(), &made)
	if rec.Code != 201 || made.GroupId == "" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var list CalendarList
	rec = do(h, "GET", "/v1/groups/"+made.GroupId+"/calendars", fx.jt.Token, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if rec.Code != 200 || len(list.Calendars) != 1 || list.Calendars[0].Name != "Family" || list.Calendars[0].Private || list.Calendars[0].Audience.Kind != CalendarAudienceKindEveryone {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	// Someone who joins later reads it too, because it stays shared with everyone.
	ctx := context.Background()
	gs := groups.NewService(fx.cal.DB, time.Now)
	inv, err := gs.Invite(ctx, fx.jt.AccountID, made.GroupId)
	if err != nil {
		t.Fatal(err)
	}
	m, err := gs.Accept(ctx, fx.rt.AccountID, inv.Token, "Robin")
	if err != nil {
		t.Fatal(err)
	}
	cat, _ := policy.Load()
	if err := policy.NewService(fx.cal.DB, cat, time.Now).SetPreset(ctx, fx.jt.AccountID, made.GroupId, m.MembershipID, "adult"); err != nil {
		t.Fatal(err)
	}
	rec = do(h, "GET", "/v1/groups/"+made.GroupId+"/calendars", fx.rt.Token, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if rec.Code != 200 || len(list.Calendars) != 1 || list.Calendars[0].Name != "Family" {
		t.Fatalf("a later member does not see it: %d %s", rec.Code, rec.Body)
	}
}
