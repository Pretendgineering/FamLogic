package main

import (
	"bufio"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A tiny mail server that keeps what it was sent.
func fakeSMTP(t *testing.T) (port string, got chan string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	got = make(chan string, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		rd := bufio.NewReader(c)
		say := func(s string) { c.Write([]byte(s + "\r\n")) }
		say("220 test ESMTP")
		var data strings.Builder
		inData := false
		for {
			line, err := rd.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimRight(line, "\r\n")
			if inData {
				if line == "." {
					inData = false
					got <- data.String()
					say("250 ok")
					continue
				}
				data.WriteString(line + "\n")
				continue
			}
			switch strings.ToUpper(strings.Fields(line + " x")[0]) {
			case "EHLO", "HELO":
				say("250 hello")
			case "MAIL", "RCPT":
				say("250 ok")
			case "DATA":
				say("354 go")
				inData = true
			case "QUIT":
				say("221 bye")
				return
			default:
				say("250 ok")
			}
		}
	}()
	_, port, _ = net.SplitHostPort(ln.Addr().String())
	return port, got
}

func TestReport(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.app.cfg.DataDir = t.TempDir() // reports are written under the data folder
	// No address set: it's saved here and the admin is told, but nothing is emailed.
	st, out := e.status("POST", "/api/report", f.mom, map[string]any{"kind": "bug", "text": "The map froze when I opened it", "app": "0.55.1", "device": "Pixel 9"})
	if st != 200 || out["saved"] != true || out["emailed"] != false {
		t.Fatalf("report without an address: %d %v", st, out)
	}
	files, _ := filepath.Glob(filepath.Join(e.app.cfg.DataDir, "reports", "*.md"))
	if len(files) == 0 {
		// DATA_DIR isn't set in tests; the report lands next to the data file.
		files, _ = filepath.Glob(filepath.Join(filepath.Dir(e.path), "reports", "*.md"))
	}
	_ = os.Getenv
	// An empty report, and a second one straight away, are refused.
	if st, _ := e.status("POST", "/api/report", f.dad, map[string]any{"text": "  "}); st != 400 {
		t.Fatalf("empty report: %d", st)
	}
	if st, _ := e.status("POST", "/api/report", f.mom, map[string]any{"text": "again"}); st != 429 {
		t.Fatalf("second report at once: %d", st)
	}
	// Through a mail server.
	port, got := fakeSMTP(t)
	e.app.mail = mailConfig{To: "reports@example.org", Host: "127.0.0.1", Port: port, From: "famlogic@example.net"}
	st, out = e.status("POST", "/api/report", f.dad, map[string]any{"kind": "feature", "text": "Please add a dark map"})
	if st != 200 || out["emailed"] != true {
		t.Fatalf("report by mail: %d %v", st, out)
	}
	msg := <-got
	if !strings.Contains(msg, "Subject: FamLogic idea: Please add a dark map") || !strings.Contains(msg, "To: reports@example.org") {
		t.Fatalf("what was sent:\n%s", msg)
	}
	if strings.Contains(msg, "Dad") || strings.Contains(msg, "Mom") {
		t.Fatalf("a name was sent:\n%s", msg)
	}
}
