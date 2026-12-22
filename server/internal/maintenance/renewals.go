package maintenance

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Renewal kinds (06AG, IDEA-203): the papers a vehicle needs and when they run out.
var renewalKinds = map[string]bool{"registration": true, "insurance": true, "inspection": true, "license": true, "permit": true, "warranty": true, "service_contract": true, "other": true}

const typeRenewal = "renewal"

// Renewal is something that expires and has to be renewed, such as insurance
// on a car. Replacing it keeps the earlier expiry in its history.
type Renewal struct {
	ID          string
	Revision    int
	Asset       string
	Kind        string
	Title       string
	Expires     string // 2026-12-31
	LeadDays    int
	Responsible string // membership that looks after it
	Notes       string
	History     []string // earlier expiry dates, newest first
}

// RenewalInput is a new renewal.
type RenewalInput struct {
	Asset, Kind, Title, Expires, Responsible, Notes string
	LeadDays                                        int
	ChangeID                                        string
}

func renewalOf(r records.Record) Renewal {
	return Renewal{ID: r.ID, Revision: r.Revision, Asset: str(r.Payload, "asset"), Kind: str(r.Payload, "kind"), Title: str(r.Payload, "title"),
		Expires: str(r.Payload, "expires"), LeadDays: int(num(r.Payload, "lead_days")), Responsible: str(r.Payload, "responsible"),
		Notes: str(r.Payload, "notes"), History: strList(r.Payload["history"])}
}

// AddRenewal records something that expires. A renewal's cost belongs in a
// service's cost, so it follows the cost permission like every other amount.
func (s *Service) AddRenewal(ctx context.Context, a Actor, in RenewalInput) (Renewal, error) {
	if _, err := s.asset(ctx, a, in.Asset); err != nil {
		return Renewal{}, err
	}
	in.Title = strings.TrimSpace(in.Title)
	if _, ok := day(in.Expires); !ok || in.Title == "" || !validText(in.Title, 120) || !validText(in.Notes, 1000) || !renewalKinds[in.Kind] ||
		in.LeadDays < 0 || in.LeadDays > 365 {
		return Renewal{}, fmt.Errorf("%w: give a title, a kind (registration, insurance, inspection, license, permit, warranty, service_contract or other) and an expiry such as 2027-03-31", ErrBad)
	}
	if in.LeadDays == 0 {
		in.LeadDays = 30 // Proposed
	}
	r, err := s.create(ctx, a, Family, map[string]any{"type": typeRenewal, "asset": in.Asset, "kind": in.Kind, "title": in.Title, "expires": in.Expires,
		"lead_days": in.LeadDays, "responsible": in.Responsible, "notes": in.Notes, "history": []any{}}, in.ChangeID)
	if err != nil {
		return Renewal{}, err
	}
	return renewalOf(r), nil
}

// Renew moves a renewal to its new expiry and keeps the old date in its history.
// A new date that is not later than the current one is refused.
func (s *Service) Renew(ctx context.Context, a Actor, id string, base int, newExpires, changeID string) (Renewal, error) {
	r, err := s.Records.Get(ctx, a, id)
	if err != nil || r.Family != Family || str(r.Payload, "type") != typeRenewal {
		return Renewal{}, ErrNotFound
	}
	cur := renewalOf(r)
	nt, ok := day(newExpires)
	ct, _ := day(cur.Expires)
	if !ok || !nt.After(ct) {
		return Renewal{}, fmt.Errorf("%w: the new expiry must be later than %s", ErrBad, cur.Expires)
	}
	hist := append([]any{cur.Expires}, anyList(r.Payload["history"])...)
	res, err := s.Records.Update(ctx, a, id, base, map[string]any{"expires": newExpires, "history": hist}, changeID)
	if err != nil {
		return Renewal{}, err
	}
	return renewalOf(res.Record), nil
}

// Renewals lists an asset's renewals, soonest expiry first.
func (s *Service) Renewals(ctx context.Context, a Actor, asset string) ([]Renewal, error) {
	if _, err := s.asset(ctx, a, asset); err != nil {
		return nil, err
	}
	rs, err := s.rows(ctx, a, typeRenewal)
	if err != nil {
		return nil, err
	}
	out := []Renewal{}
	for _, r := range rs {
		if x := renewalOf(r); x.Asset == asset {
			out = append(out, x)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Expires != out[j].Expires {
			return out[i].Expires < out[j].Expires
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// renewalDue is a renewal that has come inside its lead time or has expired.
func renewalDue(r Renewal, today string) bool {
	e, ok := day(r.Expires)
	t, _ := day(today)
	return ok && !t.Before(e.AddDate(0, 0, -r.LeadDays))
}
