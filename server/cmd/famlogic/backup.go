package main

import (
	"context"
	"fmt"
	"github.com/pretendgineering/famlogic/server/internal/audit"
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

// envKitPassphrase carries the recovery kit passphrase for `kit export` and
// `kit import`, so it never appears in a command line or shell history.
const envKitPassphrase = "FAMLOGIC_KIT_PASSPHRASE"

// backupCommand handles the operator commands: `famlogic backup [--stdout]`,
// `famlogic restore <file|->`, `famlogic kit export`, `famlogic kit import` and `famlogic release-outbound`.
// It reports handled=false for any other arguments. stdin carries a kit or an
// archive when the command is given "-" or `kit import`.
func backupCommand(ctx context.Context, in io.Reader, out, errOut io.Writer, args []string, getenv func(string) string) (code int, handled bool) {
	if len(args) == 0 || (args[0] != "backup" && args[0] != "restore" && args[0] != "kit" && args[0] != "release-outbound") {
		return 0, false
	}
	if args[0] == "kit" {
		return kitCommand(in, out, errOut, args[1:], getenv), true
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
	src := backup.Sources{Vault: layout.Vault, Blobs: layout.Blobs}
	if args[0] == "restore" {
		if _, err := os.Stat(filepath.Join(cfg.KeyDir, crypto.BackupKeyFile)); err != nil {
			return fail("the key mount has no backup key yet. On a new host run `famlogic kit import` with your recovery kit first")
		}
	}
	if args[0] == "release-outbound" {
		// Until the admin console exists, the person running the server ends the
		// post-restore hold here once they have looked over the restored data.
		db, err := store.Open(dbPath)
		if err != nil {
			return fail("%s", err)
		}
		defer db.Close()
		if held, _ := backup.OutboundHeld(ctx, db); !held {
			fmt.Fprintln(out, "outbound channels are not held")
			return 0, true
		}
		if err := backup.ReleaseOutbound(ctx, db); err != nil {
			return fail("%s", err)
		}
		leave(layout.Root, "operator.outbound.released", "from the command line")
		fmt.Fprintln(out, "outbound channels released; reminders and notifications resume")
		return 0, true
	}
	key, _, err := crypto.OpenBackupKey(cfg.KeyDir)
	if err != nil {
		return fail("%s", err)
	}
	switch args[0] {
	case "backup":
		toStdout := len(args) == 2 && args[1] == "--stdout"
		if len(args) > 1 && !toStdout {
			return fail("usage: famlogic backup [--stdout]")
		}
		if _, err := os.Stat(dbPath); err != nil {
			return fail("there is no database to back up")
		}
		db, err := store.Open(dbPath)
		if err != nil {
			return fail("%s", err)
		}
		defer db.Close()
		if toStdout {
			// The sealed archive goes to the caller (for an off-box copy); the
			// message goes to stderr so the archive stays clean.
			if err := backup.Create(ctx, db, key, out, src); err != nil {
				return fail("%s", err)
			}
			leave(layout.Root, "operator.backup.copied", "sealed archive written to standard output")
			return 0, true
		}
		p, err := backup.CreateInDir(ctx, db, key, layout.Backups, time.Now(), src)
		if err != nil {
			return fail("%s", err)
		}
		fmt.Fprintf(out, "backup written to %s\n", p)
		leave(layout.Root, "operator.backup.made", "written to the backup folder")
	case "restore":
		if len(args) != 2 {
			return fail("usage: famlogic restore <archive file, or - to read it from standard input>")
		}
		in2 := in
		if args[1] != "-" {
			f, err := os.Open(args[1])
			if err != nil {
				return fail("%s", err)
			}
			defer f.Close()
			in2 = f
		}
		if err := backup.Restore(ctx, in2, key, dbPath, src, time.Now()); err != nil {
			return fail("%s", err)
		}
		leave(layout.Root, "operator.restored", "a backup was put back; outbound channels held")
		fmt.Fprintln(out, "restored. Outbound channels stay held until a Server Admin has reviewed the restore.")
	}
	return 0, true
}

// kitCommand handles `famlogic kit export` (writes the recovery kit to standard
// output) and `famlogic kit import` (reads a kit from standard input onto an
// empty key mount, as on a clean host). The passphrase comes from
// FAMLOGIC_KIT_PASSPHRASE.
func kitCommand(in io.Reader, out, errOut io.Writer, args []string, getenv func(string) string) int {
	fail := func(format string, a ...any) int {
		fmt.Fprintf(errOut, "famlogic kit: "+format+"\n", a...)
		return 1
	}
	if len(args) != 1 || (args[0] != "export" && args[0] != "import") {
		return fail("usage: famlogic kit export > kit.json   or   famlogic kit import < kit.json (passphrase in %s)", envKitPassphrase)
	}
	pass := getenv(envKitPassphrase)
	if pass == "" {
		return fail("set %s to the kit passphrase (at least %d characters)", envKitPassphrase, crypto.MinPassphraseLength)
	}
	keyDir := getenv(config.EnvKeyDir)
	if keyDir == "" {
		return fail("%s is not set", config.EnvKeyDir)
	}
	if args[0] == "import" {
		file, err := io.ReadAll(io.LimitReader(in, 1<<20))
		if err != nil {
			return fail("%s", err)
		}
		kit, err := crypto.ImportKit(file, pass, keyDir)
		if err != nil {
			return fail("%s", err)
		}
		leave(getenv(config.EnvDataDir), "operator.kit.imported", "keys put back from a recovery kit")
		fmt.Fprintf(errOut, "keys restored from the kit made %s. Now run: famlogic restore <backup file>\n", kit.CreatedAt.Format("2 January 2006"))
		return 0
	}
	master, err := crypto.LoadMaster(keyDir)
	if err != nil {
		return fail("%s", err)
	}
	backupKey, _, err := crypto.OpenBackupKey(keyDir)
	if err != nil {
		return fail("%s", err)
	}
	kit, err := crypto.ExportKit(master, backupKey, pass, time.Now())
	if err != nil {
		return fail("%s", err)
	}
	if _, err := out.Write(append(kit, '\n')); err != nil {
		return fail("%s", err)
	}
	leave(getenv(config.EnvDataDir), "operator.kit.exported", "a recovery kit was written")
	return 0
}

// leave notes a command for the audit log. If it cannot be written the command has still done its work; the operator is told on the error
// stream by the callers that have one, and otherwise it is simply not noted.
func leave(dataDir, action, detail string) {
	_ = audit.LeaveForServer(dataDir, action, detail, time.Now())
}
