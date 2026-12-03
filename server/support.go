package main

// The admin's support corner (Settings → Reports and logs in the console): the
// problems and ideas the family sent, kept as notes in DATA_DIR/reports (handled ones
// move to reports/done), and the server's log as one Markdown file to attach when
// asking for help. Passwords, keys and tokens are taken out of the log file.

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type reportItem struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Time   int64  `json:"time"`
	Text   string `json:"text"`
	From   string `json:"from,omitempty"`
	App    string `json:"app,omitempty"`
	Device string `json:"device,omitempty"`
	Server string `json:"server,omitempty"`
	Done   bool   `json:"done"`
}

var reportName = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}-\d{6}-(bug|feature)\.md$`)

func (s *Server) reportsDir() string { return filepath.Join(s.cfg.DataDir, "reports") }

// parseReport reads one report note (see handleReport for its shape).
func parseReport(name string, raw []byte, done bool) reportItem {
	it := reportItem{ID: name, Done: done, Kind: "bug"}
	if strings.HasSuffix(name, "-feature.md") {
		it.Kind = "feature"
	}
	if t, err := time.ParseInLocation("2006-01-02-150405", name[:17], time.Local); err == nil {
		it.Time = t.UnixMilli()
	}
	body := string(raw)
	if i := strings.Index(body, "\n\n"); i >= 0 && strings.HasPrefix(body, "# ") {
		body = body[i+2:]
	}
	meta := ""
	if i := strings.LastIndex(body, "\n\n--\n"); i >= 0 {
		body, meta = body[:i], body[i+5:]
	}
	it.Text = strings.TrimSpace(body)
	for _, line := range strings.Split(meta, "\n") {
		k, v, _ := strings.Cut(line, " ")
		v = strings.TrimSpace(v)
		switch k {
		case "From":
			it.From = v
		case "App":
			it.App = v
		case "Device":
			it.Device = v
		case "Server":
			it.Server = v
		}
	}
	return it
}

// GET /api/admin/reports: newest first, handled ones last.
func (s *Server) handleReports(w http.ResponseWriter, r *http.Request) {
	out := []reportItem{}
	for _, done := range []bool{false, true} {
		dir := s.reportsDir()
		if done {
			dir = filepath.Join(dir, "done")
		}
		entries, _ := os.ReadDir(dir)
		var list []reportItem
		for _, e := range entries {
			if e.IsDir() || !reportName.MatchString(e.Name()) {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				continue
			}
			list = append(list, parseReport(e.Name(), raw, done))
		}
		sort.Slice(list, func(i, j int) bool { return list[i].ID > list[j].ID })
		out = append(out, list...)
	}
	writeJSON(w, http.StatusOK, map[string]any{"reports": out})
}

// POST /api/admin/reports/{id} {done}: handled, or back to new. DELETE removes it.
func (s *Server) handleReportUpdate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !reportName.MatchString(id) {
		writeError(w, http.StatusNotFound, "no such report")
		return
	}
	newPath, donePath := filepath.Join(s.reportsDir(), id), filepath.Join(s.reportsDir(), "done", id)
	cur := newPath
	if _, err := os.Stat(cur); err != nil {
		cur = donePath
		if _, err := os.Stat(cur); err != nil {
			writeError(w, http.StatusNotFound, "no such report")
			return
		}
	}
	if r.Method == http.MethodDelete {
		if err := os.Remove(cur); err != nil {
			writeError(w, http.StatusInternalServerError, "could not delete it")
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	var body struct {
		Done bool `json:"done"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	to := newPath
	if body.Done {
		to = donePath
		_ = os.MkdirAll(filepath.Dir(donePath), 0o755)
	}
	if to != cur {
		if err := os.Rename(cur, to); err != nil {
			writeError(w, http.StatusInternalServerError, "could not save")
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// redactor takes secrets out of text before it leaves the server.
func (s *Server) redactor() func(string) string {
	secrets := []string{s.cfg.AdminPassword, os.Getenv("SMTP_PASS")}
	c := s.store.Assistant()
	secrets = append(secrets, c.Key)
	if c.Fallback != nil {
		secrets = append(secrets, c.Fallback.Key)
	}
	patterns := []*regexp.Regexp{
		regexp.MustCompile(`(?i)(bearer\s+)[A-Za-z0-9._~+/=-]{8,}`),
		regexp.MustCompile(`(?i)((?:api[_-]?key|token|password|passwd|secret|key)["']?\s*[:=]\s*["']?)[^\s"'&,]{4,}`),
		regexp.MustCompile(`\b(fl|sk|gsk|xai)[-_][A-Za-z0-9_-]{12,}`),
	}
	return func(t string) string {
		for _, sec := range secrets {
			if len(sec) >= 4 {
				t = strings.ReplaceAll(t, sec, "[hidden]")
			}
		}
		for i, p := range patterns {
			if i == 2 {
				t = p.ReplaceAllString(t, "[hidden key]")
			} else {
				t = p.ReplaceAllString(t, "${1}[hidden]")
			}
		}
		return t
	}
}

// hostOnly shows where a model lives without anything secret in its address.
func hostOnly(raw string) string {
	if raw == "" {
		return "(none)"
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "(not a valid address)"
	}
	return u.Scheme + "://" + u.Host + u.Path
}

// GET /api/admin/logs.md?days=3: the support file.
func (s *Server) handleLogsMarkdown(w http.ResponseWriter, r *http.Request) {
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	if days <= 0 {
		days = 3
	}
	days = min(days, logDaysKept)
	clean := s.redactor()
	var b strings.Builder
	now := time.Now()
	fmt.Fprintf(&b, "# FamLogic logs\n\nMade %s. Passwords, keys and tokens are taken out.\n\n", now.Format("2006-01-02 15:04 MST"))

	b.WriteString("## Server\n\n")
	fmt.Fprintf(&b, "- Version: %s\n", version)
	var on []string
	for id, yes := range s.store.Modules().Enabled {
		if yes {
			on = append(on, id)
		}
	}
	sort.Strings(on)
	fmt.Fprintf(&b, "- Modules on: %s\n", strings.Join(on, ", "))
	fmt.Fprintf(&b, "- People: %d\n", len(s.store.Members()))
	fmt.Fprintf(&b, "- Report email set up: %v\n\n", s.reportEnabled())

	c := s.store.Assistant()
	b.WriteString("## Steward\n\n")
	fmt.Fprintf(&b, "- On: %v (children too: %v)\n", c.Enabled, c.Everyone)
	fmt.Fprintf(&b, "- Main model: %s, from %s (%s), key set: %v\n", orNone(c.Model), orNone(c.Source), hostOnly(c.URL), c.Key != "")
	if c.Fallback != nil && c.Fallback.URL != "" {
		fmt.Fprintf(&b, "- Fallback: %s (%s), key set: %v; hand over hard requests: %v; wait %ds\n", c.Fallback.Model, hostOnly(c.Fallback.URL), c.Fallback.Key != "", c.HandOff, c.Timeout)
	} else {
		b.WriteString("- Fallback: none\n")
	}
	fmt.Fprintf(&b, "- Prompt: %s; real names to the cloud: %v; web search: %v\n", orNone(c.Mode), c.ShowNames, c.SearchURL != "")
	if len(c.Routes) > 0 {
		var rs []string
		for k, v := range c.Routes {
			rs = append(rs, k+"="+v)
		}
		sort.Strings(rs)
		fmt.Fprintf(&b, "- Which model for what: %s\n", strings.Join(rs, ", "))
	}
	brain.mu.Lock()
	running, runErr, dlErr := brain.running, brain.runErr, brain.dlErr
	brain.mu.Unlock()
	if c.Source == "builtin" || running != "" || runErr != "" || dlErr != "" {
		fmt.Fprintf(&b, "- Built-in engine: running %s, ready %v", orNone(running), running != "" && brainReady())
		if runErr != "" {
			fmt.Fprintf(&b, ", error: %s", clean(runErr))
		}
		if dlErr != "" {
			fmt.Fprintf(&b, ", download error: %s", clean(dlErr))
		}
		b.WriteString("\n")
	}
	b.WriteString("\n")

	evalMu.Lock()
	ev := evalLatest
	evalMu.Unlock()
	if ev != nil {
		fmt.Fprintf(&b, "## Last Steward test\n\n%s, %s prompt, %s: %d of %d right", ev.Model, ev.Mode, time.UnixMilli(ev.When).Format("2006-01-02 15:04"), ev.Passed, len(ev.Results))
		if !ev.Done {
			fmt.Fprintf(&b, " (still running, %d to go)", ev.Total-len(ev.Results))
		}
		b.WriteString("\n\n| Test | Result | Time | Rounds | Actions | Why / reply |\n|---|---|---|---|---|---|\n")
		for _, r := range ev.Results {
			res := "pass"
			if !r.Pass {
				res = "FAIL"
			}
			rounds, acts := 0, []string{}
			for _, t := range r.Turns {
				rounds += t.Rounds
				acts = append(acts, t.Actions...)
			}
			note := r.Why
			if note == "" {
				note = r.Reply
			}
			fmt.Fprintf(&b, "| %s | %s | %.1f s | %d | %s | %s |\n", r.ID, res, float64(r.MS)/1000, rounds, mdCell(strings.Join(acts, ", ")), mdCell(clean(oneLine(note, 300))))
		}
		b.WriteString("\n")
	}

	recentTurnsMu.Lock()
	turns := append([]turnStats(nil), recentTurns...)
	recentTurnsMu.Unlock()
	if len(turns) > 0 {
		b.WriteString("## Recent Steward answers\n\n| When | Model | OK | Time | Rounds | Tokens read / written | Actions | Error |\n|---|---|---|---|---|---|---|---|\n")
		for _, t := range turns {
			model := t.Model
			if t.Fallback {
				model += " (fallback: " + t.Why + ")"
			}
			fmt.Fprintf(&b, "| %s | %s | %v | %.1f s | %d | %d / %d | %s | %s |\n", time.UnixMilli(t.Time).Format("01-02 15:04:05"), mdCell(model), t.OK, float64(t.MS)/1000, t.Rounds, t.Prompt, t.Completion, mdCell(strings.Join(t.Actions, ", ")), mdCell(clean(t.Error)))
		}
		b.WriteString("\n")
	}

	b.WriteString("## Log\n\n")
	names, _ := filepath.Glob(filepath.Join(s.cfg.VaultDir, ".logs", "????-??-??.md"))
	sort.Strings(names)
	if len(names) > days {
		names = names[len(names)-days:]
	}
	if len(names) == 0 {
		b.WriteString("Nothing logged yet.\n")
	}
	for _, n := range names {
		raw, err := os.ReadFile(n)
		if err != nil {
			continue
		}
		text := string(raw)
		// Just the lines, under a smaller heading (each note starts with its own title).
		if i := strings.Index(text, "\n- "); i >= 0 {
			text = text[i+1:]
		} else {
			text = ""
		}
		const most = 300_000
		if len(text) > most {
			text = "- (earlier lines left out)\n" + text[len(text)-most:]
		}
		fmt.Fprintf(&b, "### %s\n\n%s\n", strings.TrimSuffix(filepath.Base(n), ".md"), clean(text))
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="famlogic-logs-%s.md"`, now.Format("2006-01-02-1504")))
	w.Header().Set("Cache-Control", "no-store")
	w.Write([]byte(b.String()))
}

func orNone(s string) string {
	if s == "" {
		return "(none)"
	}
	return s
}

func mdCell(s string) string {
	return strings.NewReplacer("|", "\\|", "\n", " ", "\r", " ").Replace(s)
}
