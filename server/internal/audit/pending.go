package audit

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// Commands run from the terminal (backup, restore, kit export and import, release-outbound) work on files and cannot always reach the log:
// a restore puts back a database that may not have the audit tables yet, and a kit has no database at all. So each leaves one line in a
// small file in the data folder, and the running server copies the lines into the log, with the time the command ran. The line holds the
// action and a few plain words, never a key, a passphrase or a path.

// PendingFile is where the commands leave their lines.
func PendingFile(dataDir string) string { return filepath.Join(dataDir, "audit-pending.jsonl") }

type pendingLine struct {
	At     time.Time `json:"at"`
	Action string    `json:"action"`
	Detail string    `json:"detail"`
}

// LeaveForServer adds one line. A failure to write it is reported to the caller, who says so but does not undo what the command did.
func LeaveForServer(dataDir, action, detail string, at time.Time) error {
	if dataDir == "" {
		return nil
	}
	f, err := os.OpenFile(PendingFile(dataDir), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	b, _ := json.Marshal(pendingLine{At: at.UTC(), Action: action, Detail: detail})
	_, err = f.Write(append(b, '\n'))
	return err
}

// ConsumePending copies the waiting lines into the log and removes the file. Lines the log cannot take yet stay for the next try. It returns
// how many it wrote.
func (s *Service) ConsumePending(ctx context.Context, dataDir string) (int, error) {
	p := PendingFile(dataDir)
	taken := p + ".taking"
	if err := os.Rename(p, taken); err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	f, err := os.Open(taken)
	if err != nil {
		return 0, err
	}
	var list []pendingLine
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var l pendingLine
		if json.Unmarshal(sc.Bytes(), &l) == nil && l.Action != "" {
			list = append(list, l)
		}
	}
	f.Close()
	n := 0
	for i, l := range list {
		if err := s.Record(ctx, Entry{At: l.At, Action: l.Action, Detail: l.Detail}); err != nil {
			// Put the rest back at the front for the next try.
			for _, rest := range list[i:] {
				_ = LeaveForServer(dataDir, rest.Action, rest.Detail, rest.At)
			}
			_ = os.Remove(taken)
			return n, err
		}
		n++
	}
	return n, os.Remove(taken)
}
