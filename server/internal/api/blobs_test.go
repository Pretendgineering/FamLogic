package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/blobs"
	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

// noRecords stands in for a module's records: nothing is attached in this test.
type noRecords struct{}

func (noRecords) Get(context.Context, records.Actor, string) (records.Record, error) {
	return records.Record{}, records.ErrNotFound
}

func upload(h http.Handler, token, group, query string, body []byte) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/v1/groups/"+group+"/blobs?"+query, bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/octet-stream")
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func TestFilesAreUploadedFetchedAndDeletedOnlyByTheirUploader(t *testing.T) {
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "f.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		t.Fatal(err)
	}
	master, _ := crypto.NewKey()
	kr, _ := crypto.NewKeyring(context.Background(), db, master, nil, time.Now)
	svc, _ := identity.NewService(db, identity.Params{Memory: 8, Time: 1, Threads: 1}, nil)
	gs := groups.NewService(db, nil)
	bs := &blobs.Service{DB: db, Dir: filepath.Join(dir, "blobs"), Seal: kr, Records: noRecords{}}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Blobs: bs, BlobMaxBytes: 8192})
	bs.MaxBytes = 8192
	ctx := context.Background()
	boot, err := svc.Bootstrap(ctx, identity.BootstrapInput{Username: "Jules", Password: pw, GroupName: "Cedar", DeviceName: "Laptop", DeviceKind: "web"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateAccount(ctx, "Casey", pw); err != nil {
		t.Fatal(err)
	}
	cs, _ := svc.Login(ctx, "Casey", pw, "Phone", "phone")
	inv, _ := gs.Invite(ctx, boot.Account.ID, boot.Group.ID)
	if _, err := gs.Accept(ctx, cs.AccountID, inv.Token, "Casey"); err != nil {
		t.Fatal(err)
	}
	svc.CreateAccount(ctx, "Outsider", pw)
	os, _ := svc.Login(ctx, "Outsider", pw, "Phone", "phone")
	jules, casey, outsider, group := boot.Session.Token, cs.Token, os.Token, boot.Group.ID
	png := append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{7}, 2000)...)

	if rec := upload(h, "", group, "purpose=document", png); rec.Code != 401 {
		t.Fatalf("signed out: %d", rec.Code)
	}
	if rec := upload(h, outsider, group, "purpose=document", png); rec.Code != 404 {
		t.Fatalf("outsider: %d", rec.Code)
	}
	if rec := upload(h, jules, group, "purpose=document", []byte("<html><script>x</script></html>")); rec.Code != 415 {
		t.Fatalf("html: %d %s", rec.Code, rec.Body)
	}
	if rec := upload(h, jules, group, "purpose=document", append(png, bytes.Repeat([]byte{7}, 9000)...)); rec.Code != 413 {
		t.Fatalf("too large: %d %s", rec.Code, rec.Body)
	}
	if rec := upload(h, jules, group, "purpose=NOT%20OK", png); rec.Code != 400 {
		t.Fatalf("purpose: %d", rec.Code)
	}
	rec := upload(h, jules, group, `purpose=document&name=%22%2F..%2Fmanual%0A.png`, png)
	if rec.Code != 201 {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body)
	}
	var b Blob
	if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil || b.State != "pending" || b.ContentType != "image/png" || b.Size != int64(len(png)) {
		t.Fatalf("blob: %+v %v", b, err)
	}

	get := func(token string) *httptest.ResponseRecorder {
		return do(h, "GET", "/v1/groups/"+group+"/blobs/"+b.Id, token, nil)
	}
	got := get(jules)
	if got.Code != 200 || !bytes.Equal(got.Body.Bytes(), png) {
		t.Fatalf("get: %d", got.Code)
	}
	for k, want := range map[string]string{"Content-Type": "image/png", "X-Content-Type-Options": "nosniff", "Cache-Control": "private, no-store"} {
		if got.Header().Get(k) != want {
			t.Errorf("%s: %q", k, got.Header().Get(k))
		}
	}
	if cd := got.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, "inline;") || strings.ContainsAny(cd[len("inline; filename="):], "/\n\\") {
		t.Errorf("Content-Disposition: %q", cd)
	}
	if !strings.Contains(got.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Error("no sandbox policy")
	}
	// A pending file is the uploader's alone: another member and an outsider get "not found".
	for name, tok := range map[string]string{"member": casey, "outsider": outsider, "signed out": ""} {
		want := 404
		if tok == "" {
			want = 401
		}
		if rec := get(tok); rec.Code != want {
			t.Errorf("%s: %d", name, rec.Code)
		}
	}
	if rec := do(h, "DELETE", "/v1/groups/"+group+"/blobs/"+b.Id, casey, nil); rec.Code != 404 {
		t.Fatalf("member deleted it: %d", rec.Code)
	}
	if rec := do(h, "DELETE", "/v1/groups/"+group+"/blobs/"+b.Id, jules, nil); rec.Code != 204 {
		t.Fatalf("delete: %d", rec.Code)
	}
	if rec := get(jules); rec.Code != 404 {
		t.Fatalf("after delete: %d", rec.Code)
	}
}
