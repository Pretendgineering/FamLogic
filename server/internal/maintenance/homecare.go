package maintenance

import (
	"context"
	"fmt"
)

// HomeJob is one recurring job a home feature brings with it.
type HomeJob struct {
	Title     string
	EveryDays int
}

// HomeFeature is something a home may have. Ticking it plans its jobs; unticking
// it stops new reminders and keeps every record (06AF). The intervals are
// Proposed starting points the family can change on each rule.
type HomeFeature struct {
	ID    string
	Label string
	Jobs  []HomeJob
}

// HomeFeatureState is a feature with whether this home has it ticked.
type HomeFeatureState struct {
	HomeFeature
	On bool
}

var homeCatalog = []HomeFeature{
	{"furnace", "Furnace or heat pump", []HomeJob{{"Replace furnace filter", 90}, {"Service the furnace", 365}}},
	{"smoke_alarms", "Smoke and carbon monoxide alarms", []HomeJob{{"Test smoke alarms", 30}, {"Replace alarm batteries", 365}}},
	{"gutters", "Gutters", []HomeJob{{"Clean the gutters", 180}}},
	{"water_heater", "Water heater", []HomeJob{{"Flush the water heater", 365}}},
	{"dryer", "Clothes dryer", []HomeJob{{"Clean the dryer vent", 365}}},
	{"fire_extinguisher", "Fire extinguisher", []HomeJob{{"Check the fire extinguisher", 365}}},
	{"air_conditioning", "Air conditioning", []HomeJob{{"Service the air conditioning", 365}}},
	{"chimney", "Chimney or fireplace", []HomeJob{{"Sweep the chimney", 365}}},
	{"septic", "Septic tank", []HomeJob{{"Pump the septic tank", 1095}}},
	{"lawn", "Lawn and garden", []HomeJob{{"Feed and treat the lawn", 90}}},
}

func homeSource(feature string, n int) string { return fmt.Sprintf("home:%s:%d", feature, n) }

func (s *Service) homeAsset(ctx context.Context, a Actor, id string) (Asset, error) {
	as, err := s.asset(ctx, a, id)
	if err != nil {
		return as, err
	}
	if as.Kind != "home" {
		return as, fmt.Errorf("%w: home care is for a home", ErrBad)
	}
	return as, nil
}

// HomeFeatures lists what a home can have, and which are ticked.
func (s *Service) HomeFeatures(ctx context.Context, a Actor, assetID string) ([]HomeFeatureState, error) {
	if _, err := s.homeAsset(ctx, a, assetID); err != nil {
		return nil, err
	}
	rules, err := s.rows(ctx, a, typeRule)
	if err != nil {
		return nil, err
	}
	on := map[string]bool{}
	for _, r := range rules {
		if src := str(r.Payload, "source"); str(r.Payload, "asset") == assetID && src != "" && boolean(r.Payload, "enabled") {
			on[src] = true
		}
	}
	out := make([]HomeFeatureState, 0, len(homeCatalog))
	for _, f := range homeCatalog {
		st := HomeFeatureState{HomeFeature: f}
		for i := range f.Jobs {
			if on[homeSource(f.ID, i)] {
				st.On = true
			}
		}
		out = append(out, st)
	}
	return out, nil
}

// SetHomeFeature ticks or unticks a feature. Ticking plans one rule per job,
// once: ticking again re-enables the same rules and never makes a second series.
// Unticking switches them off and leaves history and any outstanding task alone.
func (s *Service) SetHomeFeature(ctx context.Context, a Actor, assetID, feature string, on bool, changeID string) error {
	if _, err := s.homeAsset(ctx, a, assetID); err != nil {
		return err
	}
	var f *HomeFeature
	for i := range homeCatalog {
		if homeCatalog[i].ID == feature {
			f = &homeCatalog[i]
		}
	}
	if f == nil || changeID == "" {
		return fmt.Errorf("%w: pick a feature from the list", ErrBad)
	}
	rules, err := s.rows(ctx, a, typeRule)
	if err != nil {
		return err
	}
	for i, j := range f.Jobs {
		src := homeSource(f.ID, i)
		var have *Rule
		for _, r := range rules {
			if str(r.Payload, "asset") == assetID && str(r.Payload, "source") == src {
				x := ruleOf(r)
				have = &x
			}
		}
		switch {
		case have != nil && have.Enabled == on:
		case have != nil:
			if _, err := s.EnableRule(ctx, a, have.ID, have.Revision, on, fmt.Sprintf("%s:%d", changeID, i)); err != nil {
				return err
			}
		case on:
			if _, err := s.SetRule(ctx, a, RuleInput{Asset: assetID, Title: j.Title, EveryDays: j.EveryDays, Source: src, ChangeID: fmt.Sprintf("%s:%d", changeID, i)}); err != nil {
				return err
			}
		}
	}
	return nil
}
