// FamLogic server: a small, private, self-hosted family hub. Modules: Map
// (location sharing, SOS, fences, trips), and more to come (chat, planner, chores).
package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

//go:embed web
var webFS embed.FS

var version = "dev"

// OpenStreetMap's own tiles. (CARTO's basemaps, used briefly, now need an API
// key; admins who have one can set TILE_URL and TILE_URL_DARK to them.)
const defaultTiles = "https://tile.openstreetmap.org/{z}/{x}/{y}.png"

type Config struct {
	Listen          string
	DataDir         string
	AdminPassword   string
	PublicURL       string
	FamilyName      string
	TileURL         string
	TileURLDark     string // tiles for apps and browsers in dark mode
	TileAttribution string
	GeocoderURL     string
	InviteTTL       time.Duration
	SilenceAfter    time.Duration // 0 = no "hasn't been in touch" alerts
	BackupDays      int           // daily backups kept; 0 = none
	VaultDir        string        // the family's Markdown notes (DATA_DIR/vault unless VAULT_DIR is set)
}

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func loadConfig() (Config, error) {
	c := Config{
		Listen:          env("LISTEN", ":8080"),
		DataDir:         env("DATA_DIR", "/data"),
		AdminPassword:   os.Getenv("ADMIN_PASSWORD"),
		PublicURL:       strings.TrimRight(env("PUBLIC_URL", ""), "/"),
		FamilyName:      env("FAMILY_NAME", "Family"),
		TileURL:         env("TILE_URL", defaultTiles),
		TileAttribution: env("TILE_ATTRIBUTION", ""),
		GeocoderURL:     env("GEOCODER_URL", "https://nominatim.openstreetmap.org/search"),
	}
	// An optional separate map for dark mode; apps dim light maps at night otherwise.
	c.TileURLDark = env("TILE_URL_DARK", "")
	if c.TileAttribution == "" {
		c.TileAttribution = "© OpenStreetMap contributors"
	}
	hours, err := strconv.Atoi(env("INVITE_HOURS", "72"))
	if err != nil || hours < 1 {
		return c, errors.New("INVITE_HOURS must be a whole number of hours, at least 1")
	}
	c.InviteTTL = time.Duration(hours) * time.Hour
	silence, err := strconv.Atoi(env("SILENCE_HOURS", "6"))
	if err != nil || silence < 0 {
		return c, errors.New("SILENCE_HOURS must be a whole number of hours (0 turns the alert off)")
	}
	c.SilenceAfter = time.Duration(silence) * time.Hour
	c.VaultDir = filepath.Clean(env("VAULT_DIR", chosenVault(c.DataDir)))
	c.BackupDays, err = strconv.Atoi(env("BACKUP_DAYS", "7"))
	if err != nil || c.BackupDays < 0 {
		return c, errors.New("BACKUP_DAYS must be a whole number (0 turns backups off)")
	}
	if len(c.AdminPassword) < 8 {
		return c, errors.New("ADMIN_PASSWORD must be set and at least 8 characters long")
	}
	return c, nil
}

func main() {
	healthcheck := flag.Bool("healthcheck", false, "check that a server on LISTEN is healthy, then exit (used by Docker)")
	evalRun := flag.Bool("steward-eval", false, "run Steward's test set against a model, print the results, then exit")
	evalURL := flag.String("url", "", "steward-eval: the model server's OpenAI-compatible address, e.g. http://localhost:8081/v1")
	evalModel := flag.String("model", "", "steward-eval: the model's name on that server")
	evalKey := flag.String("key", os.Getenv("STEWARD_EVAL_KEY"), "steward-eval: an API key, if the server needs one (or STEWARD_EVAL_KEY)")
	evalMode := flag.String("mode", "skills", "steward-eval: skills (small prompt) or full (every action typed)")
	evalSource := flag.String("source", "server", "steward-eval: server (a local model server) or cloud")
	evalLevels := flag.String("levels", "", "steward-eval: which cases: quick, more, safety (comma-separated; empty for all)")
	evalOut := flag.String("out", "", "steward-eval: also write the report as JSON to this file")
	flag.Parse()

	if *healthcheck {
		os.Exit(runHealthcheck(env("LISTEN", ":8080")))
	}
	if *evalRun {
		os.Exit(runEvalCommand(*evalURL, *evalModel, *evalKey, *evalMode, *evalSource, *evalLevels, *evalOut))
	}

	cfg, err := loadConfig()
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	// Started as root (the image's default): hand the folders to PUID:PGID and
	// carry on as that user. Already someone else: nothing to do.
	if err := dropPrivileges(cfg.DataDir, cfg.VaultDir); err != nil {
		log.Fatalf("switching user: %v", err)
	}
	keepLog(cfg.VaultDir)
	if err := applyPendingRestore(cfg.DataDir, cfg.VaultDir); err != nil {
		log.Printf("restore: %v", err)
	}
	dataFile := filepath.Join(cfg.DataDir, "famlogic.json")
	store, err := OpenStore(dataFile)
	if err == nil {
		err = store.EnsureDefaultCircle(cfg.FamilyName)
	}
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			log.Fatalf("can't write to %s (%v). The container runs as user %d; make sure that user owns the data folder, "+
				"or run the container as the folder's owner (user: in docker-compose.yml).", cfg.DataDir, err, os.Getuid())
		}
		log.Fatalf("opening data file in %s: %v", cfg.DataDir, err)
	}

	store.mu.RLock()
	applyFamilyZone(store.d.TimeZone)
	setDayEnds(store.d.DayEnds)
	store.mu.RUnlock()
	static, _ := fs.Sub(webFS, "web")
	app := NewServer(cfg, store, static)
	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           app.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	bg, stopBg := context.WithCancel(context.Background())
	defer stopBg()
	go store.WatchSilence(bg, cfg.SilenceAfter)
	go store.KeepBackups(bg, filepath.Join(cfg.DataDir, "backups"), cfg.BackupDays)
	if app.vault != nil {
		go app.vault.Keep(bg, store)
	}
	go app.KeepChoreReminders(bg)
	go app.KeepRoutineEnds(bg)
	go app.KeepChoreEnds(bg)
	go app.KeepWeather(bg)
	go app.KeepWrapUp(bg)
	go app.KeepCheckPlans(bg)
	go app.KeepChatSummaries(bg)
	go app.KeepFeeds(bg)
	app.startBrainIfChosen() // Assistant's built-in model, if it uses one

	go func() {
		log.Printf("FamLogic %s listening on %s (data in %s, vault in %s, running as %d:%d)", version, cfg.Listen, cfg.DataDir, cfg.VaultDir, os.Getuid(), os.Getgid())
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	restart := make(chan struct{}, 1)
	app.restart = func() {
		select {
		case restart <- struct{}{}:
		default:
		}
	}
	again := false
	select {
	case <-stop:
	case <-restart:
		again = true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
	stopBg()
	app.stopBrain()
	if app.chat != nil {
		app.chat.Close()
	}
	if again {
		// Start over in the same process (so it works with or without Docker's restart policy).
		exe, err := os.Executable()
		if err == nil {
			log.Printf("restarting")
			err = syscall.Exec(exe, os.Args, os.Environ())
		}
		log.Fatalf("restart: %v (start FamLogic again to finish)", err)
	}
}

func runHealthcheck(listen string) int {
	port := listen[strings.LastIndex(listen, ":")+1:]
	client := http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://127.0.0.1:" + port + "/healthz")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
