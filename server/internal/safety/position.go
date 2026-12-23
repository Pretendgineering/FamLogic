package safety

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Zones says whether a reading falls inside any of the person's private zones. Inside any zone, whatever its
// mode, a position is never shared by an SOS or a journey: the hidden place must never be revealed.
type Zones interface {
	Inside(ctx context.Context, group, member string, lat, lng float64) (bool, error)
}

// LiveFor is how old a position can be and still be called live; older ones are labelled last known.
const LiveFor = 3 * time.Minute

// Fix is a position a phone reports.
type Fix struct {
	Lat, Lng, AccuracyM float64
	At                  time.Time // zero means now
}

// Position is a shared position. Live is false when it is older than three minutes: it is then the last
// position from outside the person's zones, and says so.
type Position struct {
	Lat       float64 `json:"lat"`
	Lng       float64 `json:"lng"`
	AccuracyM float64 `json:"accuracyM"`
	At        string  `json:"at"`
	Live      bool    `json:"live"`
}

type storedFix struct {
	Lat float64 `json:"a"`
	Lng float64 `json:"o"`
	Acc float64 `json:"c"`
}

func (f Fix) valid() bool {
	return !math.IsNaN(f.Lat) && !math.IsNaN(f.Lng) && f.Lat >= -90 && f.Lat <= 90 && f.Lng >= -180 && f.Lng <= 180 && f.AccuracyM >= 0 && f.AccuracyM <= 100000
}

// keep stores the first of the readings that is outside every zone, newer than what is kept. It says
// nothing about a reading that was dropped: the answer is the same as for one that was simply older.
func (s *Service) keep(ctx context.Context, table, id, group, subject string, tag string, fixes ...*Fix) error {
	if s.Seal == nil {
		return errors.New("safety: no sealer")
	}
	var have string
	if err := s.DB.QueryRowContext(ctx, `SELECT pos_at FROM `+table+` WHERE id = ?`, id).Scan(&have); err != nil {
		return err
	}
	now := s.now()
	for _, f := range fixes {
		if f == nil {
			continue
		}
		if !f.valid() {
			return ErrBad
		}
		at := f.At
		if at.IsZero() {
			at = now
		}
		if at.After(now.Add(time.Minute)) {
			return ErrBad
		}
		if have != "" && !at.After(parse(have)) {
			continue
		}
		if s.Zones != nil {
			in, err := s.Zones.Inside(ctx, group, subject, f.Lat, f.Lng)
			if err != nil {
				return err
			}
			if in {
				continue
			}
		}
		if err := s.Seal.EnsureGroup(ctx, group); err != nil {
			return err
		}
		raw, _ := json.Marshal(storedFix{Lat: f.Lat, Lng: f.Lng, Acc: f.AccuracyM})
		sealed, err := s.Seal.Seal(ctx, group, crypto.ClassSensitive, raw, []byte(tag+":"+id))
		if err != nil {
			return err
		}
		_, err = s.DB.ExecContext(ctx, `UPDATE `+table+` SET pos_sealed = ?, pos_at = ? WHERE id = ?`, sealed, stamp(at), id)
		return err
	}
	return nil
}

// read gives the kept position, or nil.
func (s *Service) read(ctx context.Context, table, id, group, tag string) (*Position, error) {
	var sealed []byte
	var at string
	if err := s.DB.QueryRowContext(ctx, `SELECT pos_sealed, pos_at FROM `+table+` WHERE id = ?`, id).Scan(&sealed, &at); err != nil {
		return nil, err
	}
	if len(sealed) == 0 || at == "" {
		return nil, nil
	}
	raw, err := s.Seal.Open(ctx, group, crypto.ClassSensitive, sealed, []byte(tag+":"+id))
	if err != nil {
		return nil, err
	}
	var f storedFix
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, err
	}
	return &Position{Lat: f.Lat, Lng: f.Lng, AccuracyM: f.Acc, At: at, Live: s.now().Sub(parse(at)) <= LiveFor}, nil
}

func (s *Service) clear(ctx context.Context, table, id string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE `+table+` SET pos_sealed = NULL, pos_at = '' WHERE id = ?`, id)
	return err
}

// ShareSOSPosition attaches where I am to my active SOS. The phone sends its current reading and, if it
// has one, its last reading from before; a reading inside any of my private zones is dropped without
// saying so, and what the contacts see is the newest reading from outside, labelled last known once it is
// more than three minutes old. A practice SOS never carries a position.
func (s *Service) ShareSOSPosition(ctx context.Context, a records.Actor, id string, current, lastKnown *Fix) (SOS, error) {
	if err := s.can(ctx, a, "interact"); err != nil {
		return SOS{}, err
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return SOS{}, err
	}
	var practice int
	if err := s.DB.QueryRowContext(ctx, `SELECT practice FROM safety_sos WHERE id = ? AND subject = ? AND group_id = ? AND state = 'active'`, id, me, a.GroupID).Scan(&practice); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return SOS{}, ErrNotFound
		}
		return SOS{}, err
	}
	if practice == 0 {
		if err := s.keep(ctx, "safety_sos", id, a.GroupID, me, "sospos", current, lastKnown); err != nil {
			return SOS{}, err
		}
	}
	return s.sos(ctx, a.GroupID, id, me)
}
