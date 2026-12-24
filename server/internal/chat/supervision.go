package chat

import (
	"context"
	"database/sql"
	"errors"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Interval is one period of Chat Supervision.
type Interval struct {
	ID         string
	Supervised Person
	Guardian   Person
	StartAt    string
	EndAt      string // empty while it is on
}

// SupervisionView is what the actor may know: the people they supervise, and who supervises them. Every
// supervised person and everyone in their conversations can see supervision; nothing is covert.
type SupervisionView struct {
	Mine []Interval // I am the guardian
	Of   []Interval // someone supervises me, current only
}

func (s *Service) notice(ctx context.Context, group, text string, supervised member) error {
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM chat_conversations WHERE group_id = ? AND kind = ?`, group, KindChannel)
	if err != nil {
		return err
	}
	var targets []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		targets = append(targets, id)
	}
	rows.Close()
	pr, err := s.DB.QueryContext(ctx, `SELECT conversation_id FROM chat_participants WHERE membership_id = ? AND left_at = ''`, supervised.id)
	if err != nil {
		return err
	}
	for pr.Next() {
		var id string
		if err := pr.Scan(&id); err != nil {
			pr.Close()
			return err
		}
		targets = append(targets, id)
	}
	pr.Close()
	for _, id := range targets {
		if _, err := s.put(ctx, group, id, "", MsgSystem, text); err != nil {
			return err
		}
	}
	return nil
}

// SetSupervision turns Chat Supervision on or off for a member, by a guardian who is a Group Admin holding
// the supervise action. Turning it on never exposes earlier messages; every change leaves a permanent
// notice in each conversation the supervised person is in.
func (s *Service) SetSupervision(ctx context.Context, a records.Actor, who string, on bool) (Interval, error) {
	guardian, err := s.me(ctx, a)
	if err != nil {
		return Interval{}, err
	}
	if ok, err := s.authority(ctx, a.GroupID, guardian); err != nil {
		return Interval{}, err
	} else if !ok {
		return Interval{}, ErrNotAllowed
	}
	sm, err := s.member(ctx, a.GroupID, who)
	if err != nil || sm.removed != "" || sm.id == guardian.id {
		return Interval{}, ErrBad
	}
	var open string
	err = s.DB.QueryRowContext(ctx, `SELECT id FROM chat_supervision WHERE group_id = ? AND supervised = ? AND guardian = ? AND end_at = ''`, a.GroupID, who, guardian.id).Scan(&open)
	hasOpen := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Interval{}, err
	}
	now := stamp(s.now())
	var id string
	switch {
	case on && hasOpen:
		id = open
	case on:
		id = ids.New("sup", s.now())
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO chat_supervision (id, group_id, supervised, guardian, start_at) VALUES (?, ?, ?, ?, ?)`, id, a.GroupID, who, guardian.id, now); err != nil {
			return Interval{}, err
		}
		if err := s.notice(ctx, a.GroupID, "Chat Supervision is on for "+sm.name+". "+guardian.name+" can read messages and polls sent from now on, not earlier ones.", sm); err != nil {
			return Interval{}, err
		}
	case hasOpen:
		id = open
		if _, err := s.DB.ExecContext(ctx, `UPDATE chat_supervision SET end_at = ? WHERE id = ?`, now, id); err != nil {
			return Interval{}, err
		}
		if err := s.notice(ctx, a.GroupID, "Chat Supervision is off for "+sm.name+". "+guardian.name+" cannot read messages or polls sent from now on.", sm); err != nil {
			return Interval{}, err
		}
	default:
		return Interval{}, ErrNotFound
	}
	var iv Interval
	iv.ID, iv.Supervised, iv.Guardian = id, Person{sm.id, sm.name}, Person{guardian.id, guardian.name}
	err = s.DB.QueryRowContext(ctx, `SELECT start_at, end_at FROM chat_supervision WHERE id = ?`, id).Scan(&iv.StartAt, &iv.EndAt)
	return iv, err
}

// Supervision lists what the actor supervises (as a guardian) and who currently supervises them.
func (s *Service) Supervision(ctx context.Context, a records.Actor) (SupervisionView, error) {
	if err := s.need(ctx, a, "view"); err != nil {
		return SupervisionView{}, err
	}
	me, err := s.me(ctx, a)
	if err != nil {
		return SupervisionView{}, err
	}
	q := `SELECT v.id, v.supervised, sm.display_name, v.guardian, g.display_name, v.start_at, v.end_at FROM chat_supervision v
		JOIN memberships sm ON sm.id = v.supervised JOIN memberships g ON g.id = v.guardian WHERE v.group_id = ? AND `
	run := func(cond string, id string) ([]Interval, error) {
		rows, err := s.DB.QueryContext(ctx, q+cond+` ORDER BY v.start_at, v.id`, a.GroupID, id)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := []Interval{}
		for rows.Next() {
			var iv Interval
			if err := rows.Scan(&iv.ID, &iv.Supervised.MembershipID, &iv.Supervised.Name, &iv.Guardian.MembershipID, &iv.Guardian.Name, &iv.StartAt, &iv.EndAt); err != nil {
				return nil, err
			}
			out = append(out, iv)
		}
		return out, rows.Err()
	}
	var out SupervisionView
	if ok, err := s.authority(ctx, a.GroupID, me); err != nil {
		return out, err
	} else if ok {
		if out.Mine, err = run(`v.guardian = ?`, me.id); err != nil {
			return out, err
		}
	}
	if out.Of, err = run(`v.supervised = ? AND v.end_at = ''`, me.id); err != nil {
		return out, err
	}
	if out.Mine == nil {
		out.Mine = []Interval{}
	}
	return out, nil
}

// ApproveContact lets a guardian approve someone for a person who may only message approved contacts.
func (s *Service) ApproveContact(ctx context.Context, a records.Actor, who, contact string, approve bool) error {
	guardian, err := s.me(ctx, a)
	if err != nil {
		return err
	}
	if ok, err := s.authority(ctx, a.GroupID, guardian); err != nil {
		return err
	} else if !ok {
		return ErrNotAllowed
	}
	w, err := s.member(ctx, a.GroupID, who)
	if err != nil || w.removed != "" {
		return ErrBad
	}
	c, err := s.member(ctx, a.GroupID, contact)
	if err != nil || c.removed != "" || c.id == w.id {
		return ErrBad
	}
	if !approve {
		_, err := s.DB.ExecContext(ctx, `DELETE FROM chat_contacts WHERE group_id = ? AND membership_id = ? AND contact_id = ?`, a.GroupID, who, contact)
		return err
	}
	_, err = s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO chat_contacts (group_id, membership_id, contact_id, approved_by, approved_at) VALUES (?, ?, ?, ?, ?)`, a.GroupID, who, contact, guardian.id, stamp(s.now()))
	return err
}
