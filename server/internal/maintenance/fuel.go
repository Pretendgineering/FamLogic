package maintenance

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// FuelFamily holds fill-ups. It is its own permission area (Fuel & Mileage, 06AI).
const FuelFamily = "fuel"

const typeFill = "fill"

// Litres in one of each volume unit. The quantity is stored in the unit it was
// entered in; these only convert for the economy figure.
var fuelUnits = map[string]float64{"l": 1, "gal_us": 3.785411784, "gal_uk": 4.54609}

// Kilometres in one mile; the economy is worked out in kilometres or hours.
const kmPerMile = 1.609344

// Fill is one fill-up. A fill with no meter reading counts toward the next
// economy figure's fuel but cannot start or end an interval.
type Fill struct {
	ID         string
	Revision   int
	Asset      string
	Date       string
	Meter      string  // the asset's meter, when a reading was given
	Reading    float64 // the meter reading at the pump
	Quantity   float64
	Unit       string // l, gal_us or gal_uk
	TotalCents int64  // price paid, 0 when not recorded
	Currency   string
	Full       bool
	Notes      string
}

// FillInput logs a fill-up.
type FillInput struct {
	Asset, Date, Meter string
	Reading            float64
	Quantity           float64
	Unit               string
	TotalCents         int64
	Currency           string
	Full               bool
	Notes              string
	ChangeID           string
}

func fillOf(r records.Record) Fill {
	return Fill{ID: r.ID, Revision: r.Revision, Asset: str(r.Payload, "asset"), Date: str(r.Payload, "on"), Meter: str(r.Payload, "meter"), Reading: num(r.Payload, "reading"),
		Quantity: num(r.Payload, "quantity"), Unit: str(r.Payload, "unit"), TotalCents: int64(num(r.Payload, "totalCents")), Currency: str(r.Payload, "currency"),
		Full: r.Payload["full"] == true, Notes: str(r.Payload, "notes")}
}

// LogFill records a fill-up on a vehicle. When it carries a meter reading the
// same reading joins the vehicle's one meter history (if the person may add
// readings), so fuel and maintenance never keep two odometers. A reading lower
// than the last is refused.
func (s *Service) LogFill(ctx context.Context, a Actor, in FillInput) (Fill, error) {
	ast, err := s.asset(ctx, a, in.Asset)
	if err != nil {
		return Fill{}, err
	}
	if in.ChangeID == "" {
		return Fill{}, fmt.Errorf("%w: missing change id", ErrBad)
	}
	if in.Date == "" {
		in.Date = s.now().Format("2006-01-02")
	}
	if _, ok := day(in.Date); !ok {
		return Fill{}, fmt.Errorf("%w: a date looks like 2026-12-22", ErrBad)
	}
	switch {
	case ast.Kind != "vehicle" && ast.Kind != "appliance" && ast.Kind != "other":
		return Fill{}, fmt.Errorf("%w: fuel goes in a vehicle or an engine", ErrBad)
	case fuelUnits[in.Unit] == 0:
		return Fill{}, fmt.Errorf("%w: the unit is l, gal_us or gal_uk", ErrBad)
	case in.Quantity <= 0 || in.Quantity > 10000 || in.TotalCents < 0 || !validText(in.Notes, 300) || !validText(in.Currency, 8):
		return Fill{}, fmt.Errorf("%w: give a quantity above zero, and a price of zero or more", ErrBad)
	case in.TotalCents > 0 && strings.TrimSpace(in.Currency) == "":
		return Fill{}, fmt.Errorf("%w: a price needs a currency", ErrBad)
	case in.Meter != "" && (!hasMeter(ast, in.Meter) || in.Reading <= 0):
		return Fill{}, fmt.Errorf("%w: pick one of the vehicle's meters and a reading above zero", ErrBad)
	case in.Meter == "" && in.Reading != 0:
		return Fill{}, fmt.Errorf("%w: a reading needs its meter", ErrBad)
	}
	if in.Meter != "" {
		prev, err := s.Fills(ctx, a, in.Asset)
		if err != nil {
			return Fill{}, err
		}
		for _, p := range prev {
			if p.Meter == in.Meter && p.Date <= in.Date && p.Reading > in.Reading {
				return Fill{}, fmt.Errorf("%w: that reading is lower than the one on %s (%v)", ErrBad, p.Date, p.Reading)
			}
		}
		// One meter history: add it there too when allowed; a lower reading is refused there.
		if _, err := s.AddReading(ctx, a, ReadingInput{Asset: in.Asset, Meter: in.Meter, Value: in.Reading, On: in.Date, Note: "fill-up", ChangeID: "fill:" + in.ChangeID}); err != nil && !errors.Is(err, records.ErrNotAllowed) {
			return Fill{}, err
		}
	}
	r, err := s.Records.Create(ctx, a, records.CreateInput{Family: FuelFamily, Schema: 1, Class: records.ClassShared, Audience: policy.Audience{Kind: policy.AudienceEveryone}, ChangeID: in.ChangeID,
		Payload: map[string]any{"type": typeFill, "asset": in.Asset, "on": in.Date, "meter": in.Meter, "reading": in.Reading, "quantity": in.Quantity, "unit": in.Unit,
			"totalCents": in.TotalCents, "currency": strings.TrimSpace(in.Currency), "full": in.Full, "notes": in.Notes}})
	if err != nil {
		return Fill{}, err
	}
	return fillOf(r.Record), nil
}

// Fills lists a vehicle's fill-ups, oldest first, for someone who may see fuel.
func (s *Service) Fills(ctx context.Context, a Actor, asset string) ([]Fill, error) {
	rs, err := s.Records.List(ctx, a, FuelFamily)
	if err != nil {
		return nil, err
	}
	out := []Fill{}
	for _, r := range rs {
		if str(r.Payload, "type") == typeFill && str(r.Payload, "asset") == asset {
			out = append(out, fillOf(r))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Date != out[j].Date {
			return out[i].Date < out[j].Date
		}
		if out[i].Reading != out[j].Reading {
			return out[i].Reading < out[j].Reading
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// Interval is one full-to-full stretch: from one full fill with a reading to the
// next, with every fill in between counted. Litres are the fuel put in after the
// first full fill up to and including the second; Distance is in kilometres for a
// distance meter and hours for an hour meter.
type Interval struct {
	From, To string // dates of the two full fills
	Distance float64
	Unit     string // km or h
	Litres   float64
	Fills    int     // fills counted, partial ones included
	Rate     float64 // litres per 100 km, or litres per hour, 0 when not calculated
}

// Economy is the fuel economy of a vehicle with the reasons for what is missing.
type Economy struct {
	Intervals []Interval
	// Note explains an empty or short result in plain words, so a missing figure is
	// never shown as a misleading zero.
	Note string
}

// FuelEconomy works out full-to-full intervals from a vehicle's fill-ups and
// meter units. A partial fill alone gives no figure.
func (s *Service) FuelEconomy(ctx context.Context, a Actor, asset string) (Economy, error) {
	ast, err := s.asset(ctx, a, asset)
	if err != nil {
		return Economy{}, err
	}
	fills, err := s.Fills(ctx, a, asset)
	if err != nil {
		return Economy{}, err
	}
	return economyOf(ast, fills), nil
}

func economyOf(ast Asset, fills []Fill) Economy {
	unit := map[string]string{}
	for _, m := range ast.Meters {
		unit[m.ID] = m.Unit
	}
	byMeter := map[string][]Fill{}
	for _, f := range fills {
		if f.Meter != "" {
			byMeter[f.Meter] = append(byMeter[f.Meter], f)
		}
	}
	var out []Interval
	for meter := range byMeter {
		// Walk this meter's fills in order; unmetered fills in between still count.
		var start *Fill
		litres := 0.0
		n := 0
		for i := range fills {
			f := fills[i]
			if f.Meter != "" && f.Meter != meter {
				continue
			}
			if start != nil {
				litres += f.Quantity * fuelUnits[f.Unit]
				n++
			}
			if !f.Full || f.Meter != meter {
				continue
			}
			if start != nil {
				dist := f.Reading - start.Reading
				switch unit[meter] {
				case "mi":
					dist *= kmPerMile
				}
				iv := Interval{From: start.Date, To: f.Date, Distance: dist, Unit: "km", Litres: litres, Fills: n}
				if unit[meter] == "h" {
					iv.Unit = "h"
				}
				if dist > 0 {
					if iv.Unit == "h" {
						iv.Rate = litres / dist
					} else {
						iv.Rate = litres / dist * 100
					}
				}
				out = append(out, iv)
			}
			cp := f
			start, litres, n = &cp, 0, 0
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].To < out[j].To })
	e := Economy{Intervals: out}
	if len(out) == 0 {
		switch {
		case len(fills) == 0:
			e.Note = "No fill-ups yet."
		case !hasFullWithReading(fills):
			e.Note = "Economy needs two full fills with a meter reading. Add the reading when you fill the tank."
		default:
			e.Note = "Economy needs a second full fill with a meter reading."
		}
	}
	return e
}

func hasFullWithReading(fills []Fill) bool {
	for _, f := range fills {
		if f.Full && f.Meter != "" {
			return true
		}
	}
	return false
}

// RemoveFill puts a fill-up in the recycle bin, where it can be restored. The
// meter reading it added to the vehicle's history stays: readings are never
// taken back, so one wrong reading is corrected with a new baseline.
func (s *Service) RemoveFill(ctx context.Context, a Actor, asset, id string) error {
	r, err := s.Records.Get(ctx, a, id)
	if err != nil || str(r.Payload, "type") != typeFill || str(r.Payload, "asset") != asset {
		return ErrNotFound
	}
	return s.Records.Delete(ctx, a, id)
}
