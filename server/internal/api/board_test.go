package api

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/board"
	"github.com/pretendgineering/famlogic/server/internal/groups"
)

func TestBoardAPI(t *testing.T) {
	fx := newCalFx(t)
	h := Handler(Deps{Version: "v", Identity: fx.ids, Groups: groups.NewService(fx.cal.DB, time.Now), Board: &board.Service{Records: fx.cal.Records}})
	g := fx.g
	if rec := do(h, "GET", g+"/boards", "", nil); rec.Code != 401 {
		t.Fatalf("%d", rec.Code)
	}
	var b Board
	rec := do(h, "POST", g+"/boards", fx.rt.Token, map[string]any{"name": "Kitchen", "audience": map[string]any{"kind": "everyone"}, "changeId": "b1"})
	_ = json.Unmarshal(rec.Body.Bytes(), &b)
	if rec.Code != 201 || b.Name != "Kitchen" || b.Private {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var mine Board
	rec = do(h, "POST", g+"/boards", fx.rt.Token, map[string]any{"name": "Mine", "changeId": "b2"})
	_ = json.Unmarshal(rec.Body.Bytes(), &mine)
	if rec.Code != 201 || !mine.Private {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	// A younger child reads the family board, never the private one, and cannot post.
	var list BoardList
	rec = do(h, "GET", g+"/boards", fx.ct.Token, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if rec.Code != 200 || len(list.Boards) != 1 || list.Boards[0].Id != b.Id {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", g+"/boards/"+mine.Id+"/notices", fx.ct.Token, nil); rec.Code != 404 {
		t.Fatalf("%d", rec.Code)
	}
	if rec := do(h, "POST", g+"/boards/"+b.Id+"/notices", fx.ct.Token, map[string]any{"text": "hi", "changeId": "n0"}); rec.Code != 403 {
		t.Fatalf("a child posted: %d", rec.Code)
	}
	var n BoardNotice
	rec = do(h, "POST", g+"/boards/"+b.Id+"/notices", fx.rt.Token, map[string]any{"title": "Dentist", "text": "Monday 4pm", "priority": "urgent", "pinned": true, "changeId": "n1"})
	_ = json.Unmarshal(rec.Body.Bytes(), &n)
	if rec.Code != 201 || n.Priority != "urgent" || !n.Pinned || n.BoardId != b.Id {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", g+"/boards/"+b.Id+"/notices", fx.rt.Token, map[string]any{"text": " ", "changeId": "n2"}); rec.Code != 400 {
		t.Fatalf("%d", rec.Code)
	}
	var ns BoardNoticeList
	rec = do(h, "GET", g+"/boards/"+b.Id+"/notices", fx.ct.Token, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &ns)
	if rec.Code != 200 || len(ns.Notices) != 1 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "DELETE", g+"/notices/"+n.Id, fx.ct.Token, nil); rec.Code == 204 {
		t.Fatal("a child removed a notice")
	}
	if rec := do(h, "DELETE", g+"/notices/"+n.Id, fx.rt.Token, nil); rec.Code != 204 {
		t.Fatalf("%d", rec.Code)
	}
	if rec := do(h, "DELETE", g+"/boards/"+b.Id, fx.rt.Token, nil); rec.Code != 204 {
		t.Fatalf("%d", rec.Code)
	}
}
