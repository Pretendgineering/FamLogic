package api

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/pretendgineering/famlogic/server/internal/push"
)

type fakePush struct {
	sub     push.Subscription
	device  string
	removed bool
}

func (f *fakePush) PublicKey(context.Context) (string, error) { return "BKEY", nil }
func (f *fakePush) Subscribe(_ context.Context, d string, s push.Subscription) error {
	if s.Endpoint == "bad" {
		return push.ErrBadSubscription
	}
	f.device, f.sub = d, s
	return nil
}
func (f *fakePush) Unsubscribe(context.Context, string) error { f.removed = true; return nil }

func TestPushRoutes(t *testing.T) {
	_, svc := setup(t)
	fp := &fakePush{}
	h := Handler(Deps{Version: "v", Identity: svc, Push: fp})
	sess, err := svc.Login(context.Background(), "Jules", pw, "phone", "web")
	if err != nil {
		t.Fatal(err)
	}
	if rec := do(h, "GET", "/v1/push/key", "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("key without sign-in: %d", rec.Code)
	}
	if rec := do(h, "GET", "/v1/push/key", sess.Token, nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), "BKEY") {
		t.Fatalf("key: %d %s", rec.Code, rec.Body.String())
	}
	body := map[string]string{"endpoint": "https://push.example/x", "p256dh": "a", "auth": "b"}
	if rec := do(h, "PUT", "/v1/push/subscription", sess.Token, body); rec.Code != 204 || fp.device != sess.DeviceID {
		t.Fatalf("subscribe: %d device %q", rec.Code, fp.device)
	}
	body["endpoint"] = "bad"
	if rec := do(h, "PUT", "/v1/push/subscription", sess.Token, body); rec.Code != 400 {
		t.Fatalf("bad: %d", rec.Code)
	}
	if rec := do(h, "DELETE", "/v1/push/subscription", sess.Token, nil); rec.Code != 204 || !fp.removed {
		t.Fatalf("unsubscribe: %d", rec.Code)
	}
}
