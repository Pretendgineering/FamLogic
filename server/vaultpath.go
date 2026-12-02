package main

// Where the notes vault lives. VAULT_DIR in the container's settings wins; otherwise
// a folder an admin picked in Settings (kept in DATA_DIR/vault_path.txt, so it can be
// read before the data file opens); otherwise DATA_DIR/vault. Changing it never moves
// or deletes anything by itself: the new folder is used as it is (a restored or
// mounted vault just works), or, if it is empty, the current notes can be copied in.

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func vaultPathFile(dataDir string) string { return filepath.Join(dataDir, "vault_path.txt") }

// chosenVault is the folder an admin picked, or the default.
func chosenVault(dataDir string) string {
	if b, err := os.ReadFile(vaultPathFile(dataDir)); err == nil {
		if p := strings.TrimSpace(string(b)); filepath.IsAbs(p) {
			return filepath.Clean(p)
		}
	}
	return filepath.Join(dataDir, "vault")
}

func dirIsEmpty(dir string) bool {
	es, err := os.ReadDir(dir)
	if err != nil {
		return true
	}
	for _, e := range es {
		if !strings.HasPrefix(e.Name(), ".") {
			return false
		}
	}
	return true
}

// copyTree copies the notes (not the hidden folders, like the logs) from one folder to another.
func copyNotes(from, to string) error {
	return filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, path)
		if rel == "." {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		dst := filepath.Join(to, rel)
		if d.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			out.Close()
			return err
		}
		return out.Close()
	})
}

// checkVaultFolder: absolute, not the root or a system folder, and writable (made if it isn't there).
func checkVaultFolder(p string) (string, error) {
	p = filepath.Clean(strings.TrimSpace(p))
	if !filepath.IsAbs(p) {
		return "", errors.New("give the whole path, starting with /, such as /data/vault or /notes")
	}
	for _, bad := range []string{"/", "/bin", "/boot", "/dev", "/etc", "/lib", "/proc", "/root", "/run", "/sbin", "/sys", "/usr", "/var"} {
		if p == bad {
			return "", errors.New("that's a system folder; pick one for the notes")
		}
	}
	if err := os.MkdirAll(p, 0o755); err != nil {
		return "", fmt.Errorf("can't make that folder: %v", err)
	}
	probe := filepath.Join(p, ".famlogic-write-test")
	if err := os.WriteFile(probe, []byte("ok"), 0o644); err != nil {
		return "", fmt.Errorf("FamLogic can't write in that folder (%v). Mount it into the container and give it the right owner (PUID and PGID)", err)
	}
	os.Remove(probe)
	return p, nil
}

// PUT /api/admin/vault {path, copy}: use another folder for the notes, then restart.
func (s *Server) handleAdminSetVault(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path string `json:"path"`
		Copy bool   `json:"copy"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if os.Getenv("VAULT_DIR") != "" {
		writeError(w, http.StatusConflict, "VAULT_DIR is set in the container's settings (docker-compose.yml): change it there")
		return
	}
	reset := strings.TrimSpace(body.Path) == ""
	target := filepath.Join(s.cfg.DataDir, "vault")
	if !reset {
		var err error
		if target, err = checkVaultFolder(body.Path); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if target == filepath.Clean(s.cfg.VaultDir) {
		writeError(w, http.StatusBadRequest, "that's the folder in use already")
		return
	}
	copied := false
	if body.Copy && dirIsEmpty(target) {
		if err := copyNotes(s.cfg.VaultDir, target); err != nil {
			writeError(w, http.StatusInternalServerError, "couldn't copy the notes: "+err.Error()+" (nothing was changed)")
			return
		}
		copied = true
	}
	var err error
	if reset {
		err = os.Remove(vaultPathFile(s.cfg.DataDir))
		if errors.Is(err, fs.ErrNotExist) {
			err = nil
		}
	} else {
		err = os.WriteFile(vaultPathFile(s.cfg.DataDir), []byte(target+"\n"), 0o644)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save the choice: "+err.Error())
		return
	}
	log.Printf("vault: the notes folder is now %s (copied: %v); restarting", target, copied)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": target, "copied": copied, "restarting": s.restart != nil})
	if s.restart != nil {
		go func() { time.Sleep(500 * time.Millisecond); s.restart() }()
	}
}
