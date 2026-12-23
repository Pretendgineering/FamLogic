package maintenance

import (
	"context"
	"database/sql"
	"fmt"
	"github.com/pretendgineering/famlogic/server/internal/season"
	"sort"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/jobs"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// JobKind and SourceKey name the daily sweep on the job engine.
const (
	JobKind   = "maintenance.remind"
	SourceKey = "maintenance.remind"
)

// dueFromRecords works out the due state of every enabled rule on one asset from
// the group's maintenance records. It is the one place due status is computed.
// A rule with no service yet counts from the day it was made (by date) or from
// the first reading (by use).
func dueFromRecords(recs []records.Record, asset, today string) []Due {
	out := []Due{}
	for _, rr := range recs {
		if str(rr.Payload, "type") != typeRule {
			continue
		}
		rule := ruleOf(rr)
		if rule.Asset != asset || !rule.Enabled || (rule.EffectiveUntil != "" && today > rule.EffectiveUntil) {
			continue
		}
		last, lastTotal, haveTotal := "", 0.0, false
		for _, sr := range recs {
			if str(sr.Payload, "type") != typeService || str(sr.Payload, "rule") != rule.ID || str(sr.Payload, "state") != StateDone {
				continue
			}
			if on := str(sr.Payload, "on"); on >= last {
				last = on
				if rule.Meter != "" && str(sr.Payload, "meter") == rule.Meter {
					lastTotal, haveTotal = num(sr.Payload, "total"), true
				}
			}
		}
		d := Due{Rule: rule, Asset: asset, LastOn: last, Creator: rr.CreatedBy}
		if rule.EveryDays > 0 {
			from := last
			if from == "" {
				from = rr.CreatedAt.Format("2006-01-02")
				if rule.EffectiveFrom > from {
					from = rule.EffectiveFrom // counts from the day the schedule starts
				}
			}
			t, _ := day(from)
			d.DueOn = t.AddDate(0, 0, rule.EveryDays).Format("2006-01-02")
			// A job that falls due out of season is due on the first day of the next season.
			d.DueOn = season.NextStart(rule.SeasonFrom, rule.SeasonTo, d.DueOn)
			now, _ := day(today)
			due, _ := day(d.DueOn)
			if now.After(due) {
				d.Overdue = true
			}
			if !now.Before(due.AddDate(0, 0, -rule.LeadDays)) {
				d.Soon = true
			}
		}
		if rule.EveryMeter > 0 && rule.Meter != "" {
			var rds []Reading
			for _, x := range recs {
				if str(x.Payload, "type") == typeReading {
					if r := readingOf(x); r.Asset == asset && r.Meter == rule.Meter {
						rds = append(rds, r)
					}
				}
			}
			sortReadings(rds)
			if len(rds) > 0 {
				if !haveTotal {
					lastTotal = rds[0].Total
					if bt := num(rr.Payload, "baseline_total"); bt > 0 {
						lastTotal = bt
					}
				}
				d.DueAtTotal = lastTotal + rule.EveryMeter
				d.Remaining = d.DueAtTotal - rds[len(rds)-1].Total
				if d.Remaining < 0 {
					d.Overdue = true
				}
				if d.Remaining <= rule.LeadMeter {
					d.Soon = true
				}
			}
		}
		// Out of season the job is quiet, the way an out-of-season chore makes nothing.
		if !season.In(rule.SeasonFrom, rule.SeasonTo, today) {
			d.Soon, d.Overdue = false, false
		}
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Overdue != out[j].Overdue {
			return out[i].Overdue
		}
		if out[i].DueOn != out[j].DueOn {
			return out[i].DueOn < out[j].DueOn
		}
		return out[i].Rule.ID < out[j].Rule.ID
	})
	return out
}

// TaskMaker makes a reminder task as a member of the group. The change id makes
// a repeat call a no-op.
type TaskMaker interface {
	MakeTask(ctx context.Context, groupID, asMembership, title, notes, due string, assignees []string, changeID string) error
}

// SweepGroup makes one reminder task for each rule that has come inside its lead
// time, once per due occurrence: the change id carries the rule and what it is
// due on, so running it again, or editing the rule, never makes a second task
// and never touches earlier tasks or history. A switched-off rule makes none.
// A task is made as whoever made the rule. It returns how many reminders are due.
func (s *Service) SweepGroup(ctx context.Context, group string, tm TaskMaker) (int, error) {
	recs, err := s.Records.ListUnfiltered(ctx, group, Family)
	if err != nil {
		return 0, err
	}
	today := s.now().Format("2006-01-02")
	var failed error
	made := 0
	for _, r := range recs {
		if str(r.Payload, "type") != typeAsset {
			continue
		}
		as := assetOf(r)
		if as.Archived {
			continue
		}
		for _, rr := range recs {
			if str(rr.Payload, "type") != typeRenewal {
				continue
			}
			if rn := renewalOf(rr); rn.Asset == as.ID && renewalDue(rn, today) {
				as2 := []string{}
				if rn.Responsible != "" {
					as2 = append(as2, rn.Responsible)
				}
				if err := tm.MakeTask(ctx, group, rr.CreatedBy, "Renew "+rn.Title+": "+as.Name, "From Maintenance: "+as.Name+", expires "+rn.Expires, rn.Expires+"T09:00:00Z", as2, "maint:renewal:"+rn.ID+":"+rn.Expires); err != nil {
					failed = err
					continue
				}
				made++
			}
		}
		for _, d := range dueFromRecords(recs, as.ID, today) {
			if !d.Soon && !d.Overdue {
				continue
			}
			key := d.DueOn
			if d.DueAtTotal > 0 {
				key += fmt.Sprintf("@%g", d.DueAtTotal)
			}
			due := ""
			if d.DueOn != "" {
				due = d.DueOn + "T09:00:00Z"
			}
			if err := tm.MakeTask(ctx, group, d.Creator, d.Rule.Title+": "+as.Name, "From Maintenance: "+as.Name, due, d.Rule.Assignees, "maint:"+d.Rule.ID+":"+key); err != nil {
				failed = err // keep going: one rule's problem must not stop the others
				continue
			}
			made++
		}
	}
	return made, failed
}

// Sweep runs SweepGroup for every group that is still open.
func (s *Service) Sweep(ctx context.Context, db *sql.DB, tm TaskMaker) error {
	rows, err := db.QueryContext(ctx, `SELECT id FROM groups WHERE archived_at IS NULL AND deleted_at IS NULL ORDER BY id`)
	if err != nil {
		return err
	}
	var gs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		gs = append(gs, id)
	}
	rows.Close()
	var failed error
	for _, g := range gs {
		if _, err := s.SweepGroup(ctx, g, tm); err != nil {
			failed = err
		}
	}
	return failed
}

// Register adds the daily sweep to the job engine; call it before the loop starts.
func (s *Service) Register(e *jobs.Engine, db *sql.DB, tm TaskMaker) {
	e.Register(JobKind, func(ctx context.Context, r jobs.Run) error { return s.Sweep(ctx, db, tm) })
}

// EnsureSource creates or refreshes the daily sweep (06:00 UTC). A sweep missed
// while the server was down runs once when it comes back.
func EnsureSource(ctx context.Context, e *jobs.Engine) error {
	return e.Put(ctx, jobs.Source{Key: SourceKey, Kind: JobKind, Start: "2026-01-01T06:00:00", Zone: "UTC",
		Rule: "FREQ=DAILY;BYHOUR=6;BYMINUTE=0", CatchUp: jobs.RunOnce, Grace: 24 * time.Hour})
}
