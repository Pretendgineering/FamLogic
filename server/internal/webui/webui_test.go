package webui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func get(path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	Handler().ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
	return rec
}

func TestServesTheAppAndFallsBackForRoutes(t *testing.T) {
	if rec := get("/"); rec.Code != 200 || !strings.Contains(rec.Body.String(), "FamLogic") {
		t.Fatalf("root: %d", rec.Code)
	}
	// A route of the app itself still gets the page, so reload works.
	if rec := get("/groups/abc"); rec.Code != 200 || !strings.Contains(rec.Body.String(), "FamLogic") {
		t.Fatalf("app route: %d", rec.Code)
	}
	// A missing file and an unknown API path do not get the page.
	if rec := get("/assets/missing.js"); rec.Code != http.StatusNotFound {
		t.Fatalf("missing file: %d", rec.Code)
	}
	if rec := get("/v1/nothing"); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown API path: %d", rec.Code)
	}
}
