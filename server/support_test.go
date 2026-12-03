package main

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestReportInboxAndLogs(t *testing.T) {
	e := newEnv(t)
	e.app.cfg.DataDir = t.TempDir() // reports are kept under the data folder
	e.do("POST", "/api/admin/login", "", map[string]string{"password": "correct horse"})
	if st, out := e.status("POST", "/api/report", "", map[string]any{"kind": "bug", "text": "The map is blank\nafter waking up", "app": "0.69.0"}); st != 200 {
		t.Fatalf("report: %d %v", st, out)
	}
	st, out := e.status("GET", "/api/admin/reports", "", nil)
	list, _ := out["reports"].([]any)
	if st != 200 || len(list) != 1 {
		t.Fatalf("inbox: %d %v", st, out)
	}
	it := list[0].(map[string]any)
	if it["text"] != "The map is blank\nafter waking up" || it["kind"] != "bug" || it["app"] != "0.69.0" || it["done"] != false || it["from"] == "" {
		t.Fatalf("item: %v", it)
	}
	id := it["id"].(string)
	if st, _ := e.status("POST", "/api/admin/reports/"+id, "", map[string]any{"done": true}); st != 204 {
		t.Fatalf("done: %d", st)
	}
	_, out = e.status("GET", "/api/admin/reports", "", nil)
	if it := out["reports"].([]any)[0].(map[string]any); it["done"] != true {
		t.Fatalf("not done: %v", it)
	}
	if st, _ := e.status("DELETE", "/api/admin/reports/"+id, "", nil); st != 204 {
		t.Fatalf("delete: %d", st)
	}
	if st, _ := e.status("DELETE", "/api/admin/reports/../../famlogic.json", "", nil); st < 300 {
		t.Fatalf("path escape: %d", st)
	}

	// The logs file: Markdown, and no admin password in it.
	req, _ := http.NewRequest("GET", e.srv.URL+"/api/admin/logs.md", nil)
	req.AddCookie(e.cookie)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	md := string(body)
	if res.StatusCode != 200 || !strings.HasPrefix(md, "# FamLogic logs") || !strings.Contains(md, "## Steward") {
		t.Fatalf("logs: %d %s", res.StatusCode, md)
	}
	if strings.Contains(md, "correct horse") {
		t.Fatal("the admin password is in the logs")
	}
	if got := e.app.redactor()("Authorization: Bearer abcdefghijklmnop and api_key=supersecret1 and correct horse"); strings.Contains(got, "abcdefghijklmnop") || strings.Contains(got, "supersecret1") || strings.Contains(got, "correct horse") {
		t.Fatalf("not redacted: %s", got)
	}
}
