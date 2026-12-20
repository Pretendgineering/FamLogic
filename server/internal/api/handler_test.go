package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func get(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestHealthzAlwaysAnswers(t *testing.T) {
	h := Handler(Deps{Version: "v", Checks: []Check{func(context.Context) string { return "broken" }}})
	rec := get(t, h, "/healthz")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"ok"`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestReadyzReportsProblems(t *testing.T) {
	ok := func(context.Context) string { return "" }
	bad := func(context.Context) string { return "the database is not answering" }
	if rec := get(t, Handler(Deps{Checks: []Check{ok}}), "/readyz"); rec.Code != 200 {
		t.Fatalf("ready: %d", rec.Code)
	}
	rec := get(t, Handler(Deps{Checks: []Check{ok, bad}}), "/readyz")
	if rec.Code != 503 {
		t.Fatalf("not ready: %d", rec.Code)
	}
	var body NotReady
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || len(body.Problems) != 1 || body.Status != NotReadyStatusNotReady {
		t.Fatalf("body %s, err %v", rec.Body, err)
	}
}

func TestPingReturnsTheVersion(t *testing.T) {
	var p Ping
	if err := json.Unmarshal(get(t, Handler(Deps{Version: "1.2.3"}), "/v1/ping").Body.Bytes(), &p); err != nil || p.Version != "1.2.3" || p.Status != PingStatusOk {
		t.Fatalf("ping %+v, err %v", p, err)
	}
}

func TestOnlyGetIsAllowed(t *testing.T) {
	rec := httptest.NewRecorder()
	Handler(Deps{}).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/healthz", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /healthz: %d", rec.Code)
	}
}
