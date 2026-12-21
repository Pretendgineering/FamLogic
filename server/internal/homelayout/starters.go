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
	if err := json.Unmarshal(templatesJSON, &raw); err != nil {
		return "", nil, fmt.Errorf("home templates: %w", err)
	}
	for _, t := range raw.Templates {
		st := Starter{ID: t.ID, Label: t.Label, Tiles: []StarterTile{}}
		for _, entry := range t.Tiles {
			id, size, _ := strings.Cut(entry, " ")
			if tile, ok := s.Tiles.Get(id); ok && tile.Offers(size) {
				st.Tiles = append(st.Tiles, StarterTile{Tile: id, Size: size})
			}
		}
		list = append(list, st)
	}
	var preset string
	err = s.DB.QueryRowContext(ctx, `SELECT preset FROM memberships WHERE id = ?`, membershipID).Scan(&preset)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", nil, err
	}
	suggested = raw.Suggest[preset]
	if suggested == "" {
		suggested = "minimal"
	}
	return suggested, list, nil
}
