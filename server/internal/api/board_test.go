package api

import (
	"encoding/json"
	"strings"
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
	// The archive follows the same reading rules: signed in, and only boards the person may read.
	if rec := do(h, "GET", g+"/boards/"+b.Id+"/notices/archive", "", nil); rec.Code != 401 {
		t.Fatalf("archive signed out: %d", rec.Code)
	}
	if rec := do(h, "GET", g+"/boards/"+mine.Id+"/notices/archive", fx.ct.Token, nil); rec.Code != 404 {
		t.Fatalf("archive of a private board: %d", rec.Code)
	}
	if rec := do(h, "GET", g+"/boards/"+b.Id+"/notices/archive", fx.ct.Token, nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"notices":[]`) {
		t.Fatalf("an empty archive: %d %s", rec.Code, rec.Body)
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
	// taken down, listed for the author, not for a child, and put back
	var td BoardNoticeList
	rec = do(h, "GET", g+"/boards/"+b.Id+"/notices/taken-down", fx.rt.Token, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &td)
	if rec.Code != 200 || len(td.Notices) != 1 || td.Notices[0].Id != n.Id {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", g+"/boards/"+b.Id+"/notices/taken-down", fx.ct.Token, nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"notices":[]`) {
		t.Fatalf("a child saw taken-down notices: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", g+"/notices/"+n.Id+"/restore", fx.ct.Token, nil); rec.Code != 404 && rec.Code != 403 {
		t.Fatalf("a child put a notice back: %d", rec.Code)
	}
	if rec := do(h, "POST", g+"/notices/"+n.Id+"/restore", fx.rt.Token, nil); rec.Code != 204 {
		t.Fatalf("%d", rec.Code)
	}
	if rec := do(h, "GET", g+"/boards/"+b.Id+"/notices", fx.ct.Token, nil); !strings.Contains(rec.Body.String(), n.Id) {
		t.Fatalf("not back: %s", rec.Body)
	}
	if rec := do(h, "DELETE", g+"/boards/"+b.Id, fx.rt.Token, nil); rec.Code != 204 {
		t.Fatalf("%d", rec.Code)
	}
}

func TestBoardAcknowledgementAPI(t *testing.T) {
	fx := newCalFx(t)
	h := Handler(Deps{Version: "v", Identity: fx.ids, Groups: groups.NewService(fx.cal.DB, time.Now), Board: &board.Service{Records: fx.cal.Records}})
	g := fx.g
	var b Board
	rec := do(h, "POST", g+"/boards", fx.rt.Token, map[string]any{"name": "Kitchen", "audience": map[string]any{"kind": "everyone"}, "changeId": "b1"})
	_ = json.Unmarshal(rec.Body.Bytes(), &b)
	var n BoardNotice
	rec = do(h, "POST", g+"/boards/"+b.Id+"/notices", fx.rt.Token, map[string]any{"title": "Rules", "text": "Shoes off", "required": true, "changeId": "n1"})
	_ = json.Unmarshal(rec.Body.Bytes(), &n)
	if rec.Code != 201 || !n.Required {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	ack := g + "/notices/" + n.Id + "/acknowledge"
	if rec := do(h, "PUT", ack, "", nil); rec.Code != 401 {
		t.Fatalf("%d", rec.Code)
	}
	if rec := do(h, "PUT", ack, fx.ct.Token, nil); rec.Code != 403 {
		t.Fatalf("a younger child acknowledged: %d", rec.Code)
	}
	if rec := do(h, "PUT", ack, fx.jt.Token, nil); rec.Code != 204 {
		t.Fatalf("%d", rec.Code)
	}
	var list BoardNoticeList
	rec = do(h, "GET", g+"/boards/"+b.Id+"/notices", fx.rt.Token, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list.Notices) != 1 || len(list.Notices[0].AcknowledgedBy) != 1 || list.Notices[0].Acknowledged || !list.CanInteract {
		t.Fatalf("%s", rec.Body)
	}
	rec = do(h, "GET", g+"/boards/"+b.Id+"/notices", fx.jt.Token, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if !list.Notices[0].Acknowledged || len(list.Notices[0].AcknowledgedBy) != 0 {
		t.Fatalf("%s", rec.Body)
	}
	if rec := do(h, "PUT", g+"/notices/nope/acknowledge", fx.jt.Token, nil); rec.Code != 404 {
		t.Fatalf("%d", rec.Code)
	}
}
