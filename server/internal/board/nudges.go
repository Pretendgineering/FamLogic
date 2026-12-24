package board

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/jobs"
	"github.com/pretendgineering/famlogic/server/internal/notify"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Reminders and escalation for acknowledgement deadlines (spec 06O, IDEA-070). A notice that asks
// for acknowledgement may carry a deadline. People who may read it, may acknowledge it and have not
// are reminded once in the day before the deadline and once after it passes. When the deadline has
// passed and someone has not acknowledged, the author is told once, as a count and never a name
// (the author can already open the notice and see who has). Proposed: escalation goes to the
// author only, until a guardian or coordinator can be named per notice.
const (
	SweepKind      = "board.ack_sweep"
	SweepSourceKey = "board.ack_sweep"
	// RemindBefore is how long before the deadline the reminder goes out.
	RemindBefore = 24 * time.Hour
	// OverdueFor is how long after the deadline people are still reminded; later, the notice is left alone.
	OverdueFor = 7 * 24 * time.Hour

	nudgeRemind   = "remind"
	nudgeOverdue  = "overdue"
	nudgeEscalate = "escalate"
)

// Notifier tells one person something (the notifications outbox).
type Notifier interface {
	Notify(ctx context.Context, n notify.Notice) (notify.Outcome, int, error)
}

// Register adds the sweep to the job engine; call it before the loop starts.
func (s *Service) Register(e *jobs.Engine) {
	e.Register(SweepKind, func(ctx context.Context, r jobs.Run) error {
		_, err := s.Sweep(ctx, s.now())
		return err
	})
}

// EnsureSource creates or refreshes the hourly sweep.
func (s *Service) EnsureSource(ctx context.Context, e *jobs.Engine) error {
	return e.Put(ctx, jobs.Source{Key: SweepSourceKey, Kind: SweepKind, Start: "2026-01-05T00:30:00", Zone: "UTC",
		Rule: "FREQ=DAILY;BYHOUR=0,1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19,20,21,22,23;BYMINUTE=30", CatchUp: jobs.RunOnce, Grace: 2 * time.Hour})
}

type person struct{ id, account string }

func (s *Service) members(ctx context.Context, group string, now time.Time) ([]person, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, account_id FROM memberships WHERE group_id = ? AND removed_at IS NULL
		AND NOT (suspended_at IS NOT NULL AND (suspended_until IS NULL OR suspended_until > ?)) ORDER BY id`, group, now.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []person
	for rows.Next() {
		var p person
		if err := rows.Scan(&p.id, &p.account); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Sweep sends the reminders and escalations that are due and returns how many people it told.
func (s *Service) Sweep(ctx context.Context, now time.Time) (int, error) {
	if s.DB == nil || s.Notify == nil || s.Allow == nil {
		return 0, nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM groups WHERE archived_at IS NULL ORDER BY id`)
	if err != nil {
		return 0, err
	}
	var gs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		gs = append(gs, id)
	}
	rows.Close()
	told := 0
	for _, g := range gs {
		n, err := s.sweepGroup(ctx, g, now)
		told += n
		if err != nil {
			return told, err
		}
	}
	return told, nil
}

func (s *Service) sent(ctx context.Context, notice, account, kind string) (bool, error) {
	var x int
	err := s.DB.QueryRowContext(ctx, `SELECT 1 FROM board_notice_nudges WHERE notice_id = ? AND account_id = ? AND kind = ?`, notice, account, kind).Scan(&x)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

func (s *Service) nudge(ctx context.Context, group, account, notice, kind, preview string, now time.Time) error {
	if _, _, err := s.Notify.Notify(ctx, notify.Notice{GroupID: group, AccountID: account, Category: Family, RecordRef: notice, Priority: notify.Normal, Preview: preview}); err != nil {
		return err
	}
	_, err := s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO board_notice_nudges (notice_id, account_id, kind, group_id, sent_at) VALUES (?, ?, ?, ?, ?)`,
		notice, account, kind, group, now.UTC().Format(time.RFC3339Nano))
	return err
}

func (s *Service) sweepGroup(ctx context.Context, group string, now time.Time) (int, error) {
	recs, err := s.Records.ListUnfiltered(ctx, group, Family)
	if err != nil {
		return 0, err
	}
	acked := map[string]map[string]bool{} // notice -> membership ids that acknowledged
	for _, r := range recs {
		if str(r.Payload, "kind") == kindAck {
			n := str(r.Payload, "notice")
			if acked[n] == nil {
				acked[n] = map[string]bool{}
			}
			acked[n][r.CreatedBy] = true
		}
	}
	var members []person
	told := 0
	for _, r := range recs {
		if str(r.Payload, "kind") != kindNotice {
			continue
		}
		n := noticeOf(r)
		if !n.Required || n.AckDeadline == "" {
			continue
		}
		deadline, err := time.Parse(time.RFC3339, n.AckDeadline)
		if err != nil || now.Before(deadline.Add(-RemindBefore)) || now.After(deadline.Add(OverdueFor)) {
			continue
		}
		if gone := s.applyEvent(ctx, group, &n); gone {
			continue
		}
		if n.Expires != "" {
			if t, err := time.Parse(time.RFC3339, n.Expires); err == nil && !t.After(now) {
				continue
			}
		}
		if members == nil {
			if members, err = s.members(ctx, group, now); err != nil {
				return told, err
			}
		}
		kind := nudgeRemind
		if !now.Before(deadline) {
			kind = nudgeOverdue
		}
		waiting, authorAccount := 0, ""
		for _, m := range members {
			if m.id == n.Author {
				authorAccount = m.account
				continue
			}
			if acked[n.ID][m.id] {
				continue
			}
			actor := records.Actor{AccountID: m.account, GroupID: group}
			if _, err := s.Records.Get(ctx, actor, n.ID); err != nil {
				continue // cannot read it
			}
			if ok, err := s.Allow(ctx, m.account, group, Family, "interact"); err != nil || !ok {
				continue // cannot acknowledge it
			}
			waiting++
			if done, err := s.sent(ctx, n.ID, m.account, kind); err != nil {
				return told, err
			} else if done {
				continue
			}
			text := "Please acknowledge: " + n.Title
			if kind == nudgeOverdue {
				text = "Acknowledgement is overdue: " + n.Title
			}
			if err := s.nudge(ctx, group, m.account, n.ID, kind, text, now); err != nil {
				return told, err
			}
			told++
		}
		if kind == nudgeOverdue && waiting > 0 && authorAccount != "" {
			if done, err := s.sent(ctx, n.ID, authorAccount, nudgeEscalate); err != nil {
				return told, err
			} else if !done {
				text := "Not yet acknowledged by everyone: " + n.Title
				if err := s.nudge(ctx, group, authorAccount, n.ID, nudgeEscalate, text, now); err != nil {
					return told, err
				}
				told++
			}
		}
	}
	return told, nil
}

const nudgeNew = "new"

// tellAboutNew tells the other people who can read a new notice that it is there. It never fails the post: a
// notice that could not be announced is still posted. Each person is told once, even if the post is retried.
func (s *Service) tellAboutNew(ctx context.Context, a Actor, n Notice) {
	if s.DB == nil || s.Notify == nil || s.Allow == nil {
		return
	}
	now := s.now()
	members, err := s.members(ctx, a.GroupID, now)
	if err != nil {
		return
	}
	text := "New notice: " + n.Title
	if n.Title == "" {
		text = "New notice: " + snippet(n.Text, 80)
	}
	for _, m := range members {
		if m.id == n.Author || m.account == a.AccountID {
			continue
		}
		actor := records.Actor{AccountID: m.account, GroupID: a.GroupID}
		if _, err := s.Records.Get(ctx, actor, n.ID); err != nil {
			continue // cannot read it
		}
		if done, err := s.sent(ctx, n.ID, m.account, nudgeNew); err != nil || done {
			continue
		}
		_ = s.nudge(ctx, a.GroupID, m.account, n.ID, nudgeNew, text, now)
	}
}

func snippet(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n]) + "..."
}
