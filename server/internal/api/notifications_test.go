package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/pretendgineering/famlogic/server/internal/notify"
)

func notifyNotice(f *evFx, preview string) notify.Notice {
	return notify.Notice{GroupID: f.group, AccountID: f.acc, Category: "chores", RecordRef: "tsk_1", Preview: preview, Priority: notify.Normal}
}

func (f *evFx) do(t *testing.T, token, method, path, body string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(method, f.srv.URL+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func TestADeviceReadsItsAlertsAtTheirPreviewLevelAndConfirmsThem(t *testing.T) {
	f := newEvFx(t)
	ctx := context.Background()
	for _, level := range []string{"full", "sender", "hidden"} {
		if n, err := f.outbox.Enqueue(ctx, notifyNotice(f, level)); err != nil || n != 1 {
			t.Fatalf("enqueue %s: %d %v", level, n, err)
		}
	}
	code, body := f.do(t, f.token, "GET", "/v1/notifications", "")
	if code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	var list struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal([]byte(body), &list); err != nil || len(list.Items) != 3 {
		t.Fatalf("list: %s %v", body, err)
	}
	has := func(i int, k string) bool { _, ok := list.Items[i][k]; return ok }
	if !has(0, "category") || !has(0, "recordRef") {
		t.Errorf("full shows category and record: %v", list.Items[0])
	}
	if !has(1, "category") || has(1, "recordRef") {
		t.Errorf("sender shows the category only: %v", list.Items[1])
	}
	if has(2, "category") || has(2, "recordRef") {
		t.Errorf("hidden shows neither: %v", list.Items[2])
	}
	// Reading confirms nothing; the stream says three wait.
	if n, _ := f.outbox.Pending(ctx, f.device); n != 3 {
		t.Fatalf("pending after reading: %d", n)
	}
	sc, closeBody := f.open(t)
	defer closeBody()
	sawNotice := false
	for sc.Scan() {
		if line := sc.Text(); line == "event: notice" {
			sc.Scan()
			if sc.Text() != `data: {"pending":3}` {
				t.Fatalf("notice: %q", sc.Text())
			}
			sawNotice = true
			break
		}
	}
	if !sawNotice {
		t.Fatal("no notice event")
	}
	// Another person's device cannot settle them.
	other, err := f.svc.CreateAccount(ctx, "Sam", pw)
	if err != nil {
		t.Fatal(err)
	}
	sess, err := f.svc.Login(ctx, "Sam", pw, "tablet", "web")
	if err != nil {
		t.Fatal(err)
	}
	_ = other
	ids := `{"ids":["` + list.Items[0]["id"].(string) + `"]}`
	if code, body := f.do(t, sess.Token, "POST", "/v1/notifications/confirm", ids); code != 200 || !strings.Contains(body, `"confirmed":0`) {
		t.Fatalf("someone else confirming: %d %s", code, body)
	}
	all := `{"ids":["` + list.Items[0]["id"].(string) + `","` + list.Items[1]["id"].(string) + `","` + list.Items[2]["id"].(string) + `"]}`
	if code, body := f.do(t, f.token, "POST", "/v1/notifications/confirm", all); code != 200 || !strings.Contains(body, `"confirmed":3`) {
		t.Fatalf("confirm: %d %s", code, body)
	}
	if code, body := f.do(t, f.token, "POST", "/v1/notifications/confirm", all); code != 200 || !strings.Contains(body, `"confirmed":0`) {
		t.Fatalf("a second confirm settles nothing: %d %s", code, body)
	}
	if _, body := f.do(t, f.token, "GET", "/v1/notifications", ""); !strings.Contains(body, `"items":[]`) {
		t.Fatalf("after: %s", body)
	}
	if code, _ := f.do(t, f.token, "POST", "/v1/notifications/confirm", `{"ids":[]}`); code != 400 {
		t.Fatalf("no ids: %d", code)
	}
	if code, _ := f.do(t, "", "GET", "/v1/notifications", ""); code != 401 {
		t.Fatalf("signed out: %d", code)
	}
}

func TestAnUrgentSosAlwaysSaysItIsOneEvenAtTheHiddenLevel(t *testing.T) {
	it := notify.Item{ID: "n1", GroupID: "g", Category: "sos", RecordRef: "sos_1", Preview: "hidden", Priority: "urgent"}
	got := shown(it)
	if got.Category == nil || *got.Category != "sos" || got.RecordRef == nil || *got.RecordRef != "sos_1" {
		t.Fatalf("a hidden SOS must still name itself so its page can open: %+v", got)
	}
	for _, other := range []notify.Item{
		{ID: "n2", GroupID: "g", Category: "sos", RecordRef: "sos_1", Preview: "hidden", Priority: "important"},
		{ID: "n3", GroupID: "g", Category: "chat", RecordRef: "conv_1", Preview: "hidden", Priority: "urgent"},
		{ID: "n4", GroupID: "g", Category: "safety", RecordRef: "a_1", Preview: "hidden", Priority: "urgent"},
	} {
		if g := shown(other); g.Category != nil || g.RecordRef != nil {
			t.Fatalf("only an urgent SOS is exempt from the hidden level: %+v", g)
		}
	}
}

func TestAChatCountShowsOnlyWhereTheCategoryDoes(t *testing.T) {
	it := notify.Item{ID: "n1", GroupID: "g", Category: "chat", RecordRef: "conv_1", Preview: "full", Priority: "normal", Count: 4}
	if got := shown(it); got.Count == nil || *got.Count != 4 {
		t.Fatalf("full: %+v", got)
	}
	it.Preview = "sender"
	if got := shown(it); got.Count == nil || *got.Count != 4 || got.RecordRef != nil {
		t.Fatalf("sender: %+v", got)
	}
	it.Preview = "hidden"
	if got := shown(it); got.Count != nil || got.Category != nil {
		t.Fatalf("a hidden alert says nothing about its kind or count: %+v", got)
	}
	it.Preview, it.Count = "full", 0
	if got := shown(it); got.Count != nil {
		t.Fatalf("no count when there is none: %+v", got)
	}
}
