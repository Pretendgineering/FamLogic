package homelayout

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

//go:embed templates.gen.json
var templatesJSON []byte

// StarterTile is one tile a starter template places.
type StarterTile struct {
	Tile string `json:"tile"`
	Size string `json:"size"`
}

// Starter is a starter layout (06D) resolved against what exists today.
type Starter struct {
	ID    string        `json:"id"`
	Label string        `json:"label"`
	Tiles []StarterTile `json:"tiles"`
}

type rawTemplates struct {
	Templates []struct {
		ID    string   `json:"id"`
		Label string   `json:"label"`
		Tiles []string `json:"tiles"`
	} `json:"templates"`
	Suggest map[string]string `json:"suggest"`
}

// Starters lists the starter templates with their tiles resolved: tiles for
// modules that are not built, or sizes the catalog does not offer, are left out
// automatically. suggested is the template for the member's role preset.
func (s *Service) Starters(ctx context.Context, membershipID string) (suggested string, list []Starter, err error) {
	var raw rawTemplates
	var group, preset, account string
	err = s.DB.QueryRowContext(ctx, `SELECT group_id, preset, account_id FROM memberships WHERE id = ?`, membershipID).Scan(&group, &preset, &account)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", nil, err
	}
	toolOn := map[string]bool{}
	canView := map[string]bool{}
	if err := json.Unmarshal(templatesJSON, &raw); err != nil {
		return "", nil, fmt.Errorf("home templates: %w", err)
	}
	for _, t := range raw.Templates {
		st := Starter{ID: t.ID, Label: t.Label, Tiles: []StarterTile{}}
		for _, entry := range t.Tiles {
			id, size, _ := strings.Cut(entry, " ")
			if tile, ok := s.Tiles.Get(id); ok && tile.Offers(size) {
				if tile.Tool != "" && s.ToolOn != nil {
					on, seen := toolOn[tile.Tool]
					if !seen {
						if on, err = s.ToolOn(ctx, group, tile.Tool); err != nil {
							return "", nil, err
						}
						toolOn[tile.Tool] = on
					}
					if !on {
						continue
					}
				}
				if area := viewArea(tile.Module); area != "" && s.CanView != nil {
					ok, seen := canView[area]
					if !seen {
						if ok, err = s.CanView(ctx, account, group, area); err != nil {
							return "", nil, err
						}
						canView[area] = ok
					}
					if !ok {
						continue
					}
				}
				st.Tiles = append(st.Tiles, StarterTile{Tile: id, Size: size})
			}
		}
		list = append(list, st)
	}
	suggested = raw.Suggest[preset]
	if suggested == "" {
		suggested = "minimal"
	}
	return suggested, list, nil
}
