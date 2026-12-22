package api

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/feed"
	"github.com/pretendgineering/famlogic/server/internal/groups"
)

func TestFeedPostsAPI(t *testing.T) {
	fx := newCalFx(t)
	h := Handler(Deps{Version: "v", Identity: fx.ids, Groups: groups.NewService(fx.cal.DB, time.Now), Feed: &feed.Service{Records: fx.cal.Records}})
	g := fx.g
	// Not signed in.
	if rec := do(h, "GET", g+"/feed/posts", "", nil); rec.Code != 401 {
		t.Fatalf("%d", rec.Code)
	}
	var p FeedPost
	rec := do(h, "POST", g+"/feed/posts", fx.rt.Token, map[string]any{"text": "Pizza on Friday", "changeId": "p1"})
	_ = json.Unmarshal(rec.Body.Bytes(), &p)
	if rec.Code != 201 || p.Text != "Pizza on Friday" || p.Id == "" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	// A younger child reads but cannot post or remove.
	var list FeedPostList
	rec = do(h, "GET", g+"/feed/posts", fx.ct.Token, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if rec.Code != 200 || len(list.Posts) != 1 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", g+"/feed/posts", fx.ct.Token, map[string]any{"text": "hi", "changeId": "p2"}); rec.Code != 403 {
		t.Fatalf("a child posted: %d", rec.Code)
	}
	if rec := do(h, "DELETE", g+"/feed/posts/"+p.Id, fx.ct.Token, nil); rec.Code == 204 {
		t.Fatal("a child removed a post")
	}
	if rec := do(h, "POST", g+"/feed/posts", fx.rt.Token, map[string]any{"text": " ", "changeId": "p3"}); rec.Code != 400 {
		t.Fatalf("%d", rec.Code)
	}
	if rec := do(h, "GET", g+"/feed/posts?before=yesterday", fx.rt.Token, nil); rec.Code != 400 {
		t.Fatalf("%d", rec.Code)
	}
	if rec := do(h, "DELETE", g+"/feed/posts/"+p.Id, fx.rt.Token, nil); rec.Code != 204 {
		t.Fatalf("%d", rec.Code)
	}
	rec = do(h, "GET", g+"/feed/posts", fx.ct.Token, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list.Posts) != 0 {
		t.Fatalf("%s", rec.Body)
	}
}
