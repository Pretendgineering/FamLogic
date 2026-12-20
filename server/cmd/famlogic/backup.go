package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/backup"
	"github.com/pretendgineering/famlogic/server/internal/config"
	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/datadir"
	"github.com/pretendgineering/famlogic/server/internal/store"
)

// backupCommand handles `famlogic backup` and `famlogic restore <file>`. It
// reports handled=false for any other arguments.
func backupCommand(ctx context.Context, out, errOut io.Writer, args []string, getenv func(string) string) (code int, handled bool) {
	if len(args) == 0 || (args[0] != "backup" && args[0] != "restore") {
		return 0, false
	}
	fail := func(format string, a ...any) (int, bool) {
		fmt.Fprintf(errOut, "famlogic "+args[0]+": "+format+"\n", a...)
		return 1, true
	}
	cfg, err := config.Load(getenv)
	if err != nil {
		return fail("%s", err)
	}
	layout, err := datadir.Prepare(cfg.DataDir)
	if err != nil {
		return fail("%s", err)
	}
	dbPath := filepath.Join(layout.DB, "famlogic.db")
	key, _, err := crypto.OpenBackupKey(cfg.KeyDir)
	if err != nil {
		return fail("%s", err)
	}
	switch args[0] {
	case "backup":
		if _, err := os.Stat(dbPath); err != nil {
			return fail("there is no database to back up")
		}
		db, err := store.Open(dbPath)
		if err != nil {
			return fail("%s", err)
		}
		defer db.Close()
		p, err := backup.CreateInDir(ctx, db, key, layout.Backups, time.Now())
		if err != nil {
			return fail("%s", err)
		}
		fmt.Fprintf(out, "backup written to %s\n", p)
	case "restore":
		if len(args) != 2 {
			return fail("usage: famlogic restore <archive file>")
		}
		f, err := os.Open(args[1])
		if err != nil {
			return fail("%s", err)
		}
		defer f.Close()
		if err := backup.Restore(ctx, f, key, dbPath, time.Now()); err != nil {
			return fail("%s", err)
		}
		fmt.Fprintln(out, "restored. Outbound channels stay held until a Server Admin has reviewed the restore.")
	}
	return 0, true
}
