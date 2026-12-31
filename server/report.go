package main

// Report a problem or ask for a feature: from the app or the console, to the
// person who looks after FamLogic. The message goes to an address built into the
// image (REPORT_TO, or the default set when the image was built), by the server's
// own mail settings (SMTP_*), or straight to that address's mail server when none
// are set. Every report is also kept as a readable note in DATA_DIR/reports, and
// the family's admin gets a notice. Names, places and family data are never sent:
// only the words typed, the server and app versions and the phone's model.

import (
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// defaultReportTo is set when the image is built (-X main.defaultReportTo=...).
var defaultReportTo = ""

// mailConfig: how this server sends mail, from the environment.
type mailConfig struct {
	To, Host, Port, User, Pass, From string
}

func loadMailConfig() mailConfig {
	return mailConfig{
		To: env("REPORT_TO", defaultReportTo), Host: env("SMTP_HOST", ""), Port: env("SMTP_PORT", "587"),
		User: env("SMTP_USER", ""), Pass: os.Getenv("SMTP_PASS"), From: env("SMTP_FROM", ""),
	}
}

var (
	reportMu   sync.Mutex
	reportLast = map[string]time.Time{}
)

type reportBody struct {
	Kind    string `json:"kind"` // bug or feature
	Text    string `json:"text"`
	App     string `json:"app"`    // the app's version, if it's the app
	Device  string `json:"device"` // the phone's make and model, if it's the app
	Android string `json:"android"`
}

func oneLine(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > n {
		s = string([]rune(s)[:n])
	}
	return s
}

// reportEnabled: reports can go somewhere (an address was built in or set).
func (s *Server) reportEnabled() bool { return s.mail.To != "" }

// POST /api/report {kind, text, app?, device?, android?}
func (s *Server) handleReport(w http.ResponseWriter, r *http.Request, me *Member) {
	var body reportBody
	if !readJSON(w, r, &body) {
		return
	}
	text := strings.TrimSpace(body.Text)
	if text == "" || utf8.RuneCountInString(text) > 4000 {
		writeError(w, http.StatusBadRequest, "say what happened, in a few words to a few paragraphs")
		return
	}
	kind := "bug"
	if body.Kind == "feature" {
		kind = "feature"
	}
	reportMu.Lock()
	if t, ok := reportLast[me.ID]; ok && time.Since(t) < 30*time.Second {
		reportMu.Unlock()
		writeError(w, http.StatusTooManyRequests, "one at a time: try again in a moment")
		return
	}
	reportLast[me.ID] = time.Now()
	reportMu.Unlock()

	now := time.Now()
	subject := "FamLogic " + map[string]string{"bug": "problem", "feature": "idea"}[kind] + ": " + oneLine(text, 60)
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n--\nServer %s\nApp %s\nDevice %s\nAndroid %s\nSent %s\n", text, version,
		oneLine(body.App, maxAppVersion), oneLine(body.Device, 60), oneLine(body.Android, 10), now.UTC().Format(time.RFC3339))
	// The note kept here says who sent it (the email doesn't).
	note := fmt.Sprintf("# %s\n\n%sFrom %s\n", subject, b.String(), oneLine(me.Name, 60))

	dir := filepath.Join(s.cfg.DataDir, "reports")
	_ = os.MkdirAll(dir, 0o755)
	file := filepath.Join(dir, now.Format("2006-01-02-150405")+"-"+kind+".md")
	_ = os.WriteFile(file, []byte(note), 0o644)

	emailed, why := false, ""
	if s.reportEnabled() {
		if err := sendMail(s.mail, subject, b.String()); err != nil {
			why = err.Error()
		} else {
			emailed = true
		}
	} else {
		why = "no address is set up to send reports to"
	}
	// The family's admin hears about it, too.
	var admins []string
	for _, m := range s.store.Members() {
		if m.Admin {
			admins = append(admins, m.ID)
		}
	}
	title := map[string]string{"bug": "A problem was reported", "feature": "An idea was sent"}[kind]
	s.store.ChoreEvents(admins, Event{Type: "notice", Name: title, Note: oneLine(text, 200)})
	writeJSON(w, http.StatusOK, map[string]any{"saved": true, "emailed": emailed, "note": why})
}

// GET /api/report: whether reports can be emailed from here.
func (s *Server) handleReportInfo(w http.ResponseWriter, r *http.Request, me *Member) {
	writeJSON(w, http.StatusOK, map[string]any{"email": s.reportEnabled()})
}

// sendMail sends one plain-text message to the report address: through the server's
// SMTP settings if it has them, otherwise straight to the address's own mail server.
func sendMail(c mailConfig, subject, body string) error {
	to, err := mail.ParseAddress(c.To)
	if err != nil {
		return fmt.Errorf("the report address isn't valid")
	}
	from := c.From
	if from == "" {
		from = c.User
	}
	if from == "" {
		from = "famlogic@" + domainOf(to.Address)
	}
	msg := "From: " + from + "\r\nTo: " + to.Address + "\r\nSubject: " + strings.NewReplacer("\r", " ", "\n", " ").Replace(subject) +
		"\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nDate: " + time.Now().Format(time.RFC1123Z) + "\r\n\r\n" + strings.ReplaceAll(body, "\n", "\r\n")
	fromAddr := from
	if a, err := mail.ParseAddress(from); err == nil {
		fromAddr = a.Address
	}
	if c.Host != "" {
		return smtpSend(net.JoinHostPort(c.Host, c.Port), c.Host, c.User, c.Pass, fromAddr, to.Address, msg)
	}
	mx, err := net.LookupMX(domainOf(to.Address))
	if err != nil || len(mx) == 0 {
		return fmt.Errorf("couldn't find the mail server for %s", domainOf(to.Address))
	}
	return smtpSend(net.JoinHostPort(strings.TrimSuffix(mx[0].Host, "."), "25"), strings.TrimSuffix(mx[0].Host, "."), "", "", fromAddr, to.Address, msg)
}

func domainOf(addr string) string {
	if i := strings.LastIndex(addr, "@"); i >= 0 {
		return addr[i+1:]
	}
	return addr
}

func smtpSend(addr, host, user, pass, from, to, msg string) error {
	conn, err := net.DialTimeout("tcp", addr, 15*time.Second)
	if err != nil {
		return err
	}
	_ = conn.SetDeadline(time.Now().Add(45 * time.Second))
	if strings.HasSuffix(addr, ":465") { // implicit TLS
		conn = tls.Client(conn, &tls.Config{ServerName: host})
	}
	cl, err := smtp.NewClient(conn, host)
	if err != nil {
		conn.Close()
		return err
	}
	defer cl.Close()
	if ok, _ := cl.Extension("STARTTLS"); ok && !strings.HasSuffix(addr, ":465") {
		if err := cl.StartTLS(&tls.Config{ServerName: host}); err != nil {
			return err
		}
	}
	if user != "" {
		if err := cl.Auth(smtp.PlainAuth("", user, pass, host)); err != nil {
			return err
		}
	}
	if err := cl.Mail(from); err != nil {
		return err
	}
	if err := cl.Rcpt(to); err != nil {
		return err
	}
	wc, err := cl.Data()
	if err != nil {
		return err
	}
	if _, err := wc.Write([]byte(msg)); err != nil {
		return err
	}
	if err := wc.Close(); err != nil {
		return err
	}
	return cl.Quit()
}
