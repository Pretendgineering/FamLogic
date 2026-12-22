package maintenance

import (
	"context"
	"fmt"
	"strings"

	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// CardFamily holds vehicle cards. It is its own permission area, separate from
// driving and from maintenance (06AG, IDEA-203), and its records are stored sealed.
const CardFamily = "vehicle_card"

const typeCard = "card"

// CardField is one line of a vehicle's card: make and model, plate, VIN,
// insurer, roadside number, emergency contact, tyre pressures or anything else.
// OnCard puts it on the offline driver card; OnSheet puts it on the printable
// glovebox sheet. A field is on neither until someone chooses, so a sensitive
// line is never shown by accident.
type CardField struct {
	ID        string
	Label     string
	Value     string
	Sensitive bool
	OnCard    bool
	OnSheet   bool
}

// Card is a vehicle's card, one per vehicle.
type Card struct {
	ID       string
	Revision int
	Asset    string
	Fields   []CardField
}

func cardOf(r records.Record) Card {
	c := Card{ID: r.ID, Revision: r.Revision, Asset: str(r.Payload, "asset"), Fields: []CardField{}}
	list, _ := r.Payload["fields"].([]any)
	for _, x := range list {
		m, _ := x.(map[string]any)
		c.Fields = append(c.Fields, CardField{ID: str(m, "id"), Label: str(m, "label"), Value: str(m, "value"),
			Sensitive: m["sensitive"] == true, OnCard: m["onCard"] == true, OnSheet: m["onSheet"] == true})
	}
	return c
}

// Card returns a vehicle's card, or an empty one (revision 0) when none is kept.
// It needs the card permission, not maintenance access.
func (s *Service) Card(ctx context.Context, a Actor, asset string) (Card, error) {
	rs, err := s.Records.List(ctx, a, CardFamily)
	if err != nil {
		return Card{}, err
	}
	for _, r := range rs {
		if str(r.Payload, "type") == typeCard && str(r.Payload, "asset") == asset {
			return cardOf(r), nil
		}
	}
	return Card{Asset: asset, Fields: []CardField{}}, nil
}

// SaveCard replaces a vehicle's card fields. base is the revision being
// replaced (0 when the card is new). The asset must be a vehicle.
func (s *Service) SaveCard(ctx context.Context, a Actor, asset string, fields []CardField, base int, changeID string) (Card, error) {
	ast, err := s.asset(ctx, a, asset)
	if err != nil {
		return Card{}, err
	}
	if ast.Kind != "vehicle" {
		return Card{}, fmt.Errorf("%w: a card is for a vehicle", ErrBad)
	}
	if len(fields) > 40 {
		return Card{}, fmt.Errorf("%w: a card holds up to 40 lines", ErrBad)
	}
	out := make([]any, 0, len(fields))
	seen := map[string]bool{}
	for i, f := range fields {
		f.Label, f.Value = strings.TrimSpace(f.Label), strings.TrimSpace(f.Value)
		if f.Label == "" || !validText(f.Label, 60) || !validText(f.Value, 300) {
			return Card{}, fmt.Errorf("%w: each line needs a label of up to 60 letters and a value of up to 300", ErrBad)
		}
		if f.ID == "" {
			f.ID = fmt.Sprintf("f%d", i+1)
		}
		if seen[f.ID] || len(f.ID) > 40 {
			return Card{}, fmt.Errorf("%w: a line id is repeated or too long", ErrBad)
		}
		seen[f.ID] = true
		out = append(out, map[string]any{"id": f.ID, "label": f.Label, "value": f.Value, "sensitive": f.Sensitive, "onCard": f.OnCard, "onSheet": f.OnSheet})
	}
	cur, err := s.Card(ctx, a, asset)
	if err != nil {
		return Card{}, err
	}
	if cur.ID == "" {
		if base != 0 {
			return Card{}, ErrNotFound
		}
		res, err := s.Records.Create(ctx, a, records.CreateInput{Family: CardFamily, Schema: 1, Class: records.ClassSensitive,
			Audience: policy.Audience{Kind: policy.AudienceEveryone}, Payload: map[string]any{"type": typeCard, "asset": asset, "fields": out}, ChangeID: changeID})
		if err != nil {
			return Card{}, err
		}
		return cardOf(res.Record), nil
	}
	res, err := s.Records.Update(ctx, a, cur.ID, base, map[string]any{"fields": out}, changeID)
	if err != nil {
		return Card{}, err
	}
	return cardOf(res.Record), nil
}

// OfflineLines is what an authorized driver's device keeps while parked: the
// lines chosen for the card, nothing else, with the vehicle's name.
func (c Card) OfflineLines() []CardField {
	out := []CardField{}
	for _, f := range c.Fields {
		if f.OnCard {
			out = append(out, f)
		}
	}
	return out
}

// SheetLines are the lines chosen for the printable glovebox sheet, in order.
func (c Card) SheetLines() []CardField {
	out := []CardField{}
	for _, f := range c.Fields {
		if f.OnSheet {
			out = append(out, f)
		}
	}
	return out
}
