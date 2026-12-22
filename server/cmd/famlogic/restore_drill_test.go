package main

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pretendgineering/famlogic/server/internal/store"
)

// TestRestoreDrill is the small version of the restore drill in docs/Install.md:
// back up a running install, lose the host, bring the keys back from the
// recovery kit, restore, and start the new host on the restored data.
func TestRestoreDrill(t *testing.T) {
	ctx := context.Background()
	oldData, oldKeys := filepath.Join(t.TempDir(), "data"), keyDir(t)
	oldEnv := map[string]string{"FAMLOGIC_DATA_DIR": oldData, "FAMLOGIC_KEY_DIR": oldKeys, "FAMLOGIC_KIT_PASSPHRASE": "a long made-up passphrase"}

	var out, errOut bytes.Buffer
	if code := run(ctx, &out, &errOut, []string{"--check"}, env(oldEnv)); code != 0 {
		t.Fatalf("first start: %d %s", code, errOut.String())
	}
	db, err := store.Open(filepath.Join(oldData, "db", "famlogic.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO instance_state (key, value, changed_at) VALUES ('drill_marker', 'cedar household', '2026-12-22T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	db.Close()

	// A backup straight to standard output, and the kit.
	var archive, kit bytes.Buffer
	if code, _ := backupCommand(ctx, nil, &archive, &errOut, []string{"backup", "--stdout"}, env(oldEnv)); code != 0 || archive.Len() == 0 {
		t.Fatalf("backup: %d %s", code, errOut.String())
	}
	if code, _ := backupCommand(ctx, nil, &kit, &errOut, []string{"kit", "export"}, env(oldEnv)); code != 0 {
		t.Fatalf("kit export: %d %s", code, errOut.String())
	}

	// A new host with nothing on it.
	newData, newKeys := filepath.Join(t.TempDir(), "data"), keyDir(t)
	newEnv := map[string]string{"FAMLOGIC_DATA_DIR": newData, "FAMLOGIC_KEY_DIR": newKeys, "FAMLOGIC_KIT_PASSPHRASE": "a long made-up passphrase"}
	errOut.Reset()
	if code, _ := backupCommand(ctx, bytes.NewReader(archive.Bytes()), &out, &errOut, []string{"restore", "-"}, env(newEnv)); code == 0 || !strings.Contains(errOut.String(), "kit import") {
		t.Fatalf("restore before the kit is imported should say so: %d %q", code, errOut.String())
	}
	bad := map[string]string{"FAMLOGIC_DATA_DIR": newData, "FAMLOGIC_KEY_DIR": newKeys, "FAMLOGIC_KIT_PASSPHRASE": "the wrong passphrase!"}
	if code, _ := backupCommand(ctx, bytes.NewReader(kit.Bytes()), &out, &errOut, []string{"kit", "import"}, env(bad)); code == 0 {
		t.Fatal("the kit opened with the wrong passphrase")
	}
	errOut.Reset()
	if code, _ := backupCommand(ctx, bytes.NewReader(kit.Bytes()), &out, &errOut, []string{"kit", "import"}, env(newEnv)); code != 0 {
		t.Fatalf("kit import: %d %s", code, errOut.String())
	}
	if code, _ := backupCommand(ctx, bytes.NewReader(archive.Bytes()), &out, &errOut, []string{"restore", "-"}, env(newEnv)); code != 0 {
		t.Fatalf("restore: %d %s", code, errOut.String())
	}
	// A second restore must not overwrite what is now there.
	if code, _ := backupCommand(ctx, bytes.NewReader(archive.Bytes()), &out, &errOut, []string{"restore", "-"}, env(newEnv)); code == 0 {
		t.Fatal("a restore overwrote an existing database")
	}
	errOut.Reset()
	if code := run(ctx, &out, &errOut, []string{"--check"}, env(newEnv)); code != 0 {
		t.Fatalf("the restored host does not start: %d %s", code, errOut.String())
	}
	db, err = store.Open(filepath.Join(newData, "db", "famlogic.db"))
	if err != nil {
		t.Fatal(err)
	}
	var v string
	if err := db.QueryRow(`SELECT value FROM instance_state WHERE key='drill_marker'`).Scan(&v); err != nil || v != "cedar household" {
		t.Fatalf("restored data is missing: %q %v", v, err)
	}
	if err := db.QueryRow(`SELECT value FROM instance_state WHERE key='outbound_hold'`).Scan(&v); err != nil || v != "restored" {
		t.Fatalf("outbound channels are not held after the restore: %q %v", v, err)
	}
	db.Close()
	out.Reset()
	if code, _ := backupCommand(ctx, nil, &out, &errOut, []string{"release-outbound"}, env(newEnv)); code != 0 || !strings.Contains(out.String(), "released") {
		t.Fatalf("release-outbound: %d %q %s", code, out.String(), errOut.String())
	}
	db, err = store.Open(filepath.Join(newData, "db", "famlogic.db"))
	if err != nil {
		t.Fatal(err)
	}
	var held int
	if db.QueryRow(`SELECT COUNT(*) FROM instance_state WHERE key='outbound_hold'`).Scan(&held); held != 0 {
		t.Fatal("the hold was not released")
	}
	db.Close()
}
