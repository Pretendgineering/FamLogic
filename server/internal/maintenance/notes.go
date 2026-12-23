package maintenance

import "github.com/pretendgineering/famlogic/server/internal/records"

// AssetNote is what the vault writes about one asset: the asset, its job
// schedules, and what was done. Costs are not part of it: they have their own
// permission and never reach a file.
type AssetNote struct {
	Record records.Record
	Asset  Asset
	Rules  []Rule
	Done   []Entry
}

// NotesFrom builds a note for every asset in the group's maintenance records,
// in the order the records came. A done service is shown without its cost.
func NotesFrom(recs []records.Record) []AssetNote {
	byAsset := map[string]*AssetNote{}
	var order []*AssetNote
	for _, r := range recs {
		if str(r.Payload, "type") == typeAsset {
			n := &AssetNote{Record: r, Asset: assetOf(r)}
			byAsset[r.ID] = n
			order = append(order, n)
		}
	}
	for _, r := range recs {
		switch str(r.Payload, "type") {
		case typeRule:
			if n := byAsset[str(r.Payload, "asset")]; n != nil {
				n.Rules = append(n.Rules, ruleOf(r))
			}
		case typeService:
			if e := entryOf(r); e.State == StateDone {
				if n := byAsset[e.Asset]; n != nil {
					e.Cost = nil
					n.Done = append(n.Done, e)
				}
			}
		}
	}
	out := make([]AssetNote, 0, len(order))
	for _, n := range order {
		out = append(out, *n)
	}
	return out
}
