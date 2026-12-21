package api

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/records"
)

type fakeChanges struct {
	gotAfter int64
	gotLimit int
	gotActor records.Actor
}

func (f *fakeChanges) Changes(_ context.Context, a records.Actor, after int64, limit int) ([]records.Change, int64, error) {
	f.gotActor, f.gotAfter, f.gotLimit = a, after, limit
	if a.GroupID == "grp_nope" {
		return nil, after, records.ErrNotFound
	}
	return []records.Change{{Seq: after + 1, Kind: "chores.created", RecordID: "rec_1", At: time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)}}, after + 2, nil
}

func TestChangeFeedRoute(t *testing.T) {
	_, svc := setup(t)
	fc := &fakeChanges{}
	h := Handler(Deps{Version: "v", Identity: svc, Changes: fc})
	sess, _ := svc.Login(context.Background(), "Jules", pw, "phone", "web")
	if rec := do(h, "GET", "/v1/groups/grp_a/changes", "", nil); rec.Code != 401 {
		t.Fatalf("no sign-in: %d", rec.Code)
	}
	rec := do(h, "GET", "/v1/groups/grp_a/changes?after=4&limit=10", sess.Token, nil)
	var got ChangeList
	json.Unmarshal(rec.Body.Bytes(), &got)
	if rec.Code != 200 || got.Next != 6 || len(got.Changes) != 1 || got.Changes[0].Seq != 5 || got.Changes[0].RecordId != "rec_1" {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if fc.gotAfter != 4 || fc.gotLimit != 10 || fc.gotActor.GroupID != "grp_a" || fc.gotActor.AccountID == "" {
		t.Fatalf("passed on: %+v", fc)
	}
	for _, bad := range []string{"?after=-1", "?after=x", "?limit=0", "?limit=500"} {
		if rec := do(h, "GET", "/v1/groups/grp_a/changes"+bad, sess.Token, nil); rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: %d", bad, rec.Code)
		}
	}
	if rec := do(h, "GET", "/v1/groups/grp_nope/changes", sess.Token, nil); rec.Code != 404 {
		t.Fatalf("not a member: %d", rec.Code)
	}
}
