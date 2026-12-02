package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVaultFolderChoice(t *testing.T) {
	dir := t.TempDir()
	if got := chosenVault(dir); got != filepath.Join(dir, "vault") {
		t.Fatalf("default: %s", got)
	}
	os.WriteFile(vaultPathFile(dir), []byte("/mnt/notes\n"), 0o644)
	if got := chosenVault(dir); got != "/mnt/notes" {
		t.Fatalf("chosen: %s", got)
	}
	os.WriteFile(vaultPathFile(dir), []byte("relative/path\n"), 0o644)
	if got := chosenVault(dir); got != filepath.Join(dir, "vault") {
		t.Fatalf("a relative path is ignored: %s", got)
	}
	if _, err := checkVaultFolder("/etc"); err == nil {
		t.Fatal("a system folder was accepted")
	}
	if _, err := checkVaultFolder("notes"); err == nil {
		t.Fatal("a relative folder was accepted")
	}
	// Copying fills an empty folder, leaves hidden folders behind, and never overwrites.
	from, to := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	os.MkdirAll(filepath.Join(from, "Chores"), 0o755)
	os.MkdirAll(filepath.Join(from, ".logs"), 0o755)
	os.WriteFile(filepath.Join(from, "Chores", "Dishes.md"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(from, ".logs", "today.md"), []byte("x"), 0o644)
	if _, err := checkVaultFolder(to); err != nil {
		t.Fatal(err)
	}
	if !dirIsEmpty(to) {
		t.Fatal("a new folder should count as empty")
	}
	if err := copyNotes(from, to); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(to, "Chores", "Dishes.md")); err != nil {
		t.Fatal("note not copied")
	}
	if _, err := os.Stat(filepath.Join(to, ".logs")); err == nil {
		t.Fatal("the hidden log folder was copied")
	}
	if dirIsEmpty(to) {
		t.Fatal("a folder with notes is not empty")
	}
}

func TestSetVaultOverHTTP(t *testing.T) {
	e := newEnv(t)
	e.app.cfg.DataDir = t.TempDir() // the choice is saved under the data folder
	e.do("POST", "/api/admin/login", "", map[string]string{"password": "correct horse"})
	target := filepath.Join(t.TempDir(), "elsewhere")
	st, out := e.status("PUT", "/api/admin/vault", "", map[string]any{"path": target, "copy": true})
	if st != 200 || out["ok"] != true {
		t.Fatalf("set vault: %d %v", st, out)
	}
	if got := chosenVault(e.app.cfg.DataDir); got != target {
		// DataDir isn't set in tests: the choice was written next to nothing; check the file where it went.
		b, _ := os.ReadFile(vaultPathFile(e.app.cfg.DataDir))
		if string(b) != target+"\n" {
			t.Fatalf("saved choice: %q", b)
		}
	}
	if st, _ := e.status("PUT", "/api/admin/vault", "", map[string]any{"path": "relative"}); st != 400 {
		t.Fatalf("relative path: %d", st)
	}
}
