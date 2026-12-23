package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/maintenance"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// MaintenanceService is the maintenance service the routes use.
type MaintenanceService interface {
	CreateAsset(ctx context.Context, a records.Actor, in maintenance.AssetInput) (maintenance.Asset, error)
	EditAsset(ctx context.Context, a records.Actor, id string, base int, in maintenance.AssetEdit, changeID string) (maintenance.Asset, error)
	Assets(ctx context.Context, a records.Actor) ([]maintenance.Asset, error)
	Detail(ctx context.Context, a records.Actor, id string) (maintenance.Detail, error)
	DueAll(ctx context.Context, a records.Actor) ([]maintenance.DueItem, error)
	SetRule(ctx context.Context, a records.Actor, in maintenance.RuleInput) (maintenance.Rule, error)
	EnableRule(ctx context.Context, a records.Actor, id string, base int, on bool, changeID string) (maintenance.Rule, error)
	ReplaceRule(ctx context.Context, a records.Actor, id string, base int, in maintenance.RuleChange) (maintenance.Rule, error)
	AddReading(ctx context.Context, a records.Actor, in maintenance.ReadingInput) (maintenance.Reading, error)
	LogService(ctx context.Context, a records.Actor, in maintenance.ServiceInput) (maintenance.Entry, error)
	HomeFeatures(ctx context.Context, a records.Actor, assetID string) ([]maintenance.HomeFeatureState, error)
	SetHomeFeature(ctx context.Context, a records.Actor, assetID, feature string, on bool, changeID string) error
	AddRenewal(ctx context.Context, a records.Actor, in maintenance.RenewalInput) (maintenance.Renewal, error)
	Renew(ctx context.Context, a records.Actor, id string, base int, newExpires, changeID string) (maintenance.Renewal, error)
	Renewals(ctx context.Context, a records.Actor, asset string) ([]maintenance.Renewal, error)
	AddDocument(ctx context.Context, a records.Actor, in maintenance.DocumentInput) (maintenance.Document, error)
	LinkDocument(ctx context.Context, a records.Actor, docID, assetID string, base int, changeID string) (maintenance.Document, error)
	Documents(ctx context.Context, a records.Actor, asset, query string) ([]maintenance.Document, error)
	RemoveDocument(ctx context.Context, a records.Actor, docID string) error
	Card(ctx context.Context, a records.Actor, asset string) (maintenance.Card, error)
	AddBinDay(ctx context.Context, a records.Actor, in maintenance.BinDayInput) (maintenance.BinDay, error)
	BinDays(ctx context.Context, a records.Actor, asset string) ([]maintenance.BinDay, error)
	RetireBinDay(ctx context.Context, a records.Actor, asset, id string, base int, changeID string) error
	LogFill(ctx context.Context, a records.Actor, in maintenance.FillInput) (maintenance.Fill, error)
	Fills(ctx context.Context, a records.Actor, asset string) ([]maintenance.Fill, error)
	RemoveFill(ctx context.Context, a records.Actor, asset, id string) error
	FuelEconomy(ctx context.Context, a records.Actor, asset string) (maintenance.Economy, error)
	SaveCard(ctx context.Context, a records.Actor, asset string, fields []maintenance.CardField, base int, changeID string) (maintenance.Card, error)
}

func apiBinDay(b maintenance.BinDay) BinDay {
	return BinDay{Id: b.ID, Revision: b.Revision, Asset: b.Asset, Name: b.Name, Start: b.Start, EveryWeeks: b.EveryWeeks, Calendar: b.Calendar, Event: b.Event, ReminderMinutes: b.Reminder}
}

func apiFill(f maintenance.Fill) FillUp {
	return FillUp{Id: f.ID, Revision: f.Revision, Asset: f.Asset, Date: f.Date, Meter: f.Meter, Reading: f.Reading, Quantity: f.Quantity, Unit: FillUpUnit(f.Unit),
		TotalCents: f.TotalCents, Currency: f.Currency, Full: f.Full, Notes: f.Notes}
}

func apiCard(c maintenance.Card) VehicleCard {
	out := VehicleCard{Revision: c.Revision, Asset: c.Asset, Fields: make([]VehicleCardField, 0, len(c.Fields))}
	if c.ID != "" {
		out.Id = &c.ID
	}
	for _, f := range c.Fields {
		out.Fields = append(out.Fields, VehicleCardField{Id: f.ID, Label: f.Label, Value: f.Value, Sensitive: f.Sensitive, OnCard: f.OnCard, OnSheet: f.OnSheet})
	}
	return out
}

func apiDocument(d maintenance.Document) MaintenanceDocument {
	return MaintenanceDocument{Id: d.ID, Revision: d.Revision, Assets: nonNil(d.Assets), Title: d.Title, Category: MaintenanceDocumentCategory(d.Category), Tags: nonNil(d.Tags),
		Url: d.URL, Blob: d.Blob, Notes: d.Notes, Receipt: d.Receipt}
}

func apiRenewal(r maintenance.Renewal) MaintenanceRenewal {
	return MaintenanceRenewal{Id: r.ID, Revision: r.Revision, Asset: r.Asset, Kind: MaintenanceRenewalKind(r.Kind), Title: r.Title, Expires: r.Expires, LeadDays: r.LeadDays,
		Responsible: r.Responsible, Notes: r.Notes, History: nonNil(r.History)}
}

func apiHomeFeatures(fs []maintenance.HomeFeatureState) HomeFeatureList {
	out := HomeFeatureList{Features: make([]HomeFeature, 0, len(fs))}
	for _, f := range fs {
		hf := HomeFeature{Id: f.ID, Label: f.Label, Ticked: f.On, Jobs: make([]HomeFeatureJob, 0, len(f.Jobs))}
		for _, j := range f.Jobs {
			hf.Jobs = append(hf.Jobs, HomeFeatureJob{Title: j.Title, EveryDays: j.EveryDays})
		}
		out.Features = append(out.Features, hf)
	}
	return out
}

func apiMaintAsset(a maintenance.Asset) MaintenanceAsset {
	out := MaintenanceAsset{Id: a.ID, Revision: a.Revision, Kind: MaintenanceAssetKind(a.Kind), Name: a.Name, Location: a.Location, Parent: a.Parent,
		Archived: a.Archived, Fields: make([]MaintenanceField, 0, len(a.Fields)), Meters: make([]MaintenanceMeter, 0, len(a.Meters))}
	for _, f := range a.Fields {
		out.Fields = append(out.Fields, MaintenanceField{Label: f.Label, Value: f.Value})
	}
	for _, m := range a.Meters {
		out.Meters = append(out.Meters, MaintenanceMeter{Id: m.ID, Name: m.Name, Unit: MaintenanceMeterUnit(m.Unit)})
	}
	return out
}

func apiMaintRule(r maintenance.Rule) MaintenanceRule {
	out := MaintenanceRule{Id: r.ID, Revision: r.Revision, Asset: r.Asset, Title: r.Title, EveryDays: r.EveryDays, Meter: r.Meter, EveryMeter: r.EveryMeter,
		LeadDays: r.LeadDays, LeadMeter: r.LeadMeter, Enabled: r.Enabled, Assignees: nonNil(r.Assignees),
		EffectiveFrom: r.EffectiveFrom, EffectiveUntil: r.EffectiveUntil, Replaces: r.Replaces}
	if r.SeasonFrom != "" {
		from, to := r.SeasonFrom, r.SeasonTo
		out.SeasonFrom, out.SeasonTo = &from, &to
	}
	return out
}

func apiMaintEntry(e maintenance.Entry) MaintenanceEntry {
	out := MaintenanceEntry{Id: e.ID, Asset: e.Asset, Rule: e.Rule, State: MaintenanceEntryState(e.State), Title: e.Title, Date: e.On, Notes: e.Notes}
	if e.HasMeter {
		m, rd := e.Meter, e.Reading
		out.Meter, out.Reading = &m, &rd
	}
	if e.Cost != nil {
		out.Cost = &MaintenanceCost{Id: e.Cost.ID, Cents: e.Cost.Cents, Currency: e.Cost.Currency, Kind: MaintenanceCostKind(e.Cost.Kind), Note: e.Cost.Note}
	}
	return out
}

func apiMaintDetail(d maintenance.Detail) MaintenanceAssetDetail {
	out := MaintenanceAssetDetail{Asset: apiMaintAsset(d.Asset), Rules: []MaintenanceRule{}, History: []MaintenanceEntry{}, Due: []MaintenanceDue{},
		Spend: MaintenanceSpend{Visible: d.Spend.Visible, ByCurrency: d.Spend.ByCurrency}}
	if out.Spend.ByCurrency == nil {
		out.Spend.ByCurrency = map[string]int64{}
	}
	for _, x := range d.Rules {
		out.Rules = append(out.Rules, apiMaintRule(x))
	}
	for _, x := range d.History {
		out.History = append(out.History, apiMaintEntry(x))
	}
	for _, x := range d.Due {
		md := MaintenanceDue{Rule: apiMaintRule(x.Rule), Overdue: x.Overdue, Soon: x.Soon}
		if x.LastOn != "" {
			v := x.LastOn
			md.LastOn = &v
		}
		if x.DueOn != "" {
			v := x.DueOn
			md.DueOn = &v
		}
		if x.DueAtTotal > 0 {
			t, rem := x.DueAtTotal, x.Remaining
			md.DueAtTotal, md.Remaining = &t, &rem
		}
		out.Due = append(out.Due, md)
	}
	return out
}

func maintenanceRoutes(mux *http.ServeMux, id Identity, gs Groups, ms MaintenanceService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		var res *policy.ResolutionError
		switch {
		case errors.Is(err, maintenance.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such asset")
		case errors.Is(err, maintenance.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.As(err, &res), errors.Is(err, maintenance.ErrBad), errors.Is(err, records.ErrBadInput), errors.Is(err, records.ErrReserved):
			writeError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, maintenance.ErrConflict):
			writeError(w, http.StatusConflict, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "something went wrong")
		}
	}
	decode := func(w http.ResponseWriter, r *http.Request, v any) bool {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(v); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return false
		}
		return true
	}
	const base = "/v1/groups/{groupId}/maintenance/assets"
	mux.HandleFunc("GET "+base, authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		list, err := ms.Assets(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := MaintenanceAssetList{Assets: make([]MaintenanceAsset, 0, len(list))}
		for _, x := range list {
			out.Assets = append(out.Assets, apiMaintAsset(x))
		}
		writeJSON(w, http.StatusOK, out)
	}))
	mux.HandleFunc("POST "+base, authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in CreateMaintenanceAssetRequest
		if !decode(w, r, &in) {
			return
		}
		c := maintenance.AssetInput{Kind: string(in.Kind), Name: in.Name, ChangeID: in.ChangeId}
		if in.Location != nil {
			c.Location = *in.Location
		}
		if in.Parent != nil {
			c.Parent = *in.Parent
		}
		if in.Fields != nil {
			for _, f := range *in.Fields {
				c.Fields = append(c.Fields, maintenance.Field{Label: f.Label, Value: f.Value})
			}
		}
		if in.Meters != nil {
			for _, m := range *in.Meters {
				c.Meters = append(c.Meters, maintenance.Meter{Name: m.Name, Unit: string(m.Unit)})
			}
		}
		as, err := ms.CreateAsset(r.Context(), a, c)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiMaintAsset(as))
	}))
	mux.HandleFunc("GET "+base+"/{assetId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		d, err := ms.Detail(r.Context(), a, r.PathValue("assetId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiMaintDetail(d))
	}))
	mux.HandleFunc("PATCH "+base+"/{assetId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in EditMaintenanceAssetRequest
		if !decode(w, r, &in) {
			return
		}
		e := maintenance.AssetEdit{Name: in.Name, Location: in.Location, Parent: in.Parent, Archived: in.Archived}
		if in.Fields != nil {
			fs := []maintenance.Field{}
			for _, f := range *in.Fields {
				fs = append(fs, maintenance.Field{Label: f.Label, Value: f.Value})
			}
			e.Fields = &fs
		}
		if in.AddMeters != nil {
			for _, m := range *in.AddMeters {
				e.AddMeters = append(e.AddMeters, maintenance.Meter{Name: m.Name, Unit: string(m.Unit)})
			}
		}
		as, err := ms.EditAsset(r.Context(), a, r.PathValue("assetId"), in.BaseRevision, e, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiMaintAsset(as))
	}))
	mux.HandleFunc("GET /v1/groups/{groupId}/maintenance/due", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		list, err := ms.DueAll(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := make([]MaintenanceDueItem, 0, len(list))
		for _, it := range list {
			x := MaintenanceDueItem{AssetId: it.AssetID, AssetName: it.AssetName, RuleId: it.Due.Rule.ID, Title: it.Due.Rule.Title, Overdue: it.Due.Overdue, Soon: it.Due.Soon, Unit: it.Unit}
			if it.Due.DueOn != "" {
				d := it.Due.DueOn
				x.DueOn = &d
			}
			if it.Due.DueAtTotal > 0 {
				rem := it.Due.Remaining
				x.Remaining = &rem
			}
			out = append(out, x)
		}
		writeJSON(w, http.StatusOK, MaintenanceDueList{Items: out})
	}))
	mux.HandleFunc("POST "+base+"/{assetId}/rules", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in CreateMaintenanceRuleRequest
		if !decode(w, r, &in) {
			return
		}
		c := maintenance.RuleInput{Asset: r.PathValue("assetId"), Title: in.Title, ChangeID: in.ChangeId}
		if in.EveryDays != nil {
			c.EveryDays = *in.EveryDays
		}
		if in.Meter != nil {
			c.Meter = *in.Meter
		}
		if in.EveryMeter != nil {
			c.EveryMeter = *in.EveryMeter
		}
		if in.LeadDays != nil {
			c.LeadDays = *in.LeadDays
		}
		if in.LeadMeter != nil {
			c.LeadMeter = *in.LeadMeter
		}
		if in.Assignees != nil {
			c.Assignees = *in.Assignees
		}
		if in.SeasonFrom != nil {
			c.SeasonFrom = *in.SeasonFrom
		}
		if in.SeasonTo != nil {
			c.SeasonTo = *in.SeasonTo
		}
		rule, err := ms.SetRule(r.Context(), a, c)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiMaintRule(rule))
	}))
	mux.HandleFunc("PUT "+base+"/{assetId}/rules/{ruleId}/enabled", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in SetMaintenanceRuleEnabledRequest
		if !decode(w, r, &in) {
			return
		}
		rule, err := ms.EnableRule(r.Context(), a, r.PathValue("ruleId"), in.BaseRevision, in.Enabled, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiMaintRule(rule))
	}))
	mux.HandleFunc("POST "+base+"/{assetId}/rules/{ruleId}/change", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in ChangeMaintenanceRuleRequest
		if !decode(w, r, &in) {
			return
		}
		c := maintenance.RuleChange{EffectiveFrom: in.EffectiveFrom, ChangeID: in.ChangeId}
		if in.EveryDays != nil {
			c.EveryDays = *in.EveryDays
		}
		if in.EveryMeter != nil {
			c.EveryMeter = *in.EveryMeter
		}
		if in.LeadDays != nil {
			c.LeadDays = *in.LeadDays
		}
		if in.LeadMeter != nil {
			c.LeadMeter = *in.LeadMeter
		}
		if in.SeasonFrom != nil || in.SeasonTo != nil {
			se := [2]string{}
			if in.SeasonFrom != nil {
				se[0] = *in.SeasonFrom
			}
			if in.SeasonTo != nil {
				se[1] = *in.SeasonTo
			}
			c.Season = &se
		}
		rule, err := ms.ReplaceRule(r.Context(), a, r.PathValue("ruleId"), in.BaseRevision, c)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiMaintRule(rule))
	}))
	mux.HandleFunc("POST "+base+"/{assetId}/readings", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in AddMaintenanceReadingRequest
		if !decode(w, r, &in) {
			return
		}
		c := maintenance.ReadingInput{Asset: r.PathValue("assetId"), Meter: in.Meter, Value: in.Value, ChangeID: in.ChangeId}
		if in.Baseline != nil {
			c.Baseline = *in.Baseline
		}
		if in.Date != nil {
			c.On = *in.Date
		}
		if in.Note != nil {
			c.Note = *in.Note
		}
		rd, err := ms.AddReading(r.Context(), a, c)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, MaintenanceReading{Id: rd.ID, Asset: rd.Asset, Meter: rd.Meter, Value: rd.Value, Total: rd.Total, Baseline: rd.Baseline, Date: rd.On, Note: &rd.Note})
	}))
	mux.HandleFunc("POST "+base+"/{assetId}/services", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in LogMaintenanceServiceRequest
		if !decode(w, r, &in) {
			return
		}
		c := maintenance.ServiceInput{Asset: r.PathValue("assetId"), Title: in.Title, ChangeID: in.ChangeId, Reading: in.Reading}
		if in.State != nil {
			c.State = string(*in.State)
		}
		if in.Rule != nil {
			c.Rule = *in.Rule
		}
		if in.Date != nil {
			c.On = *in.Date
		}
		if in.Notes != nil {
			c.Notes = *in.Notes
		}
		if in.Meter != nil {
			c.Meter = *in.Meter
		}
		if in.Cost != nil {
			n := ""
			if in.Cost.Note != nil {
				n = *in.Cost.Note
			}
			c.Cost = &maintenance.CostInput{Cents: in.Cost.Cents, Currency: in.Cost.Currency, Kind: string(in.Cost.Kind), Note: n}
		}
		e, err := ms.LogService(r.Context(), a, c)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiMaintEntry(e))
	}))
	mux.HandleFunc("GET "+base+"/{assetId}/home-features", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		fs, err := ms.HomeFeatures(r.Context(), a, r.PathValue("assetId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiHomeFeatures(fs))
	}))
	mux.HandleFunc("PUT "+base+"/{assetId}/home-features/{featureId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in SetHomeFeatureRequest
		if !decode(w, r, &in) {
			return
		}
		if err := ms.SetHomeFeature(r.Context(), a, r.PathValue("assetId"), r.PathValue("featureId"), in.Ticked, in.ChangeId); err != nil {
			fail(w, err)
			return
		}
		fs, err := ms.HomeFeatures(r.Context(), a, r.PathValue("assetId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiHomeFeatures(fs))
	}))
	mux.HandleFunc("GET "+base+"/{assetId}/renewals", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		rs, err := ms.Renewals(r.Context(), a, r.PathValue("assetId"))
		if err != nil {
			fail(w, err)
			return
		}
		out := MaintenanceRenewalList{Renewals: make([]MaintenanceRenewal, 0, len(rs))}
		for _, x := range rs {
			out.Renewals = append(out.Renewals, apiRenewal(x))
		}
		writeJSON(w, http.StatusOK, out)
	}))
	mux.HandleFunc("POST "+base+"/{assetId}/renewals", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in AddMaintenanceRenewalRequest
		if !decode(w, r, &in) {
			return
		}
		c := maintenance.RenewalInput{Asset: r.PathValue("assetId"), Kind: string(in.Kind), Title: in.Title, Expires: in.Expires, ChangeID: in.ChangeId}
		if in.LeadDays != nil {
			c.LeadDays = *in.LeadDays
		}
		if in.Responsible != nil {
			c.Responsible = *in.Responsible
		}
		if in.Notes != nil {
			c.Notes = *in.Notes
		}
		rn, err := ms.AddRenewal(r.Context(), a, c)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiRenewal(rn))
	}))
	mux.HandleFunc("PUT "+base+"/{assetId}/renewals/{renewalId}/renew", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in RenewMaintenanceRenewalRequest
		if !decode(w, r, &in) {
			return
		}
		rn, err := ms.Renew(r.Context(), a, r.PathValue("renewalId"), in.BaseRevision, in.Expires, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiRenewal(rn))
	}))
	mux.HandleFunc("GET /v1/groups/{groupId}/maintenance/documents", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		ds, err := ms.Documents(r.Context(), a, "", r.URL.Query().Get("q"))
		if err != nil {
			fail(w, err)
			return
		}
		out := MaintenanceDocumentList{Documents: make([]MaintenanceDocument, 0, len(ds))}
		for _, d := range ds {
			out.Documents = append(out.Documents, apiDocument(d))
		}
		writeJSON(w, http.StatusOK, out)
	}))
	mux.HandleFunc("GET "+base+"/{assetId}/documents", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		ds, err := ms.Documents(r.Context(), a, r.PathValue("assetId"), r.URL.Query().Get("q"))
		if err != nil {
			fail(w, err)
			return
		}
		out := MaintenanceDocumentList{Documents: make([]MaintenanceDocument, 0, len(ds))}
		for _, d := range ds {
			out.Documents = append(out.Documents, apiDocument(d))
		}
		writeJSON(w, http.StatusOK, out)
	}))
	mux.HandleFunc("POST "+base+"/{assetId}/documents", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in AddMaintenanceDocumentRequest
		if !decode(w, r, &in) {
			return
		}
		c := maintenance.DocumentInput{Assets: []string{r.PathValue("assetId")}, Title: in.Title, ChangeID: in.ChangeId}
		if in.AlsoFor != nil {
			c.Assets = append(c.Assets, *in.AlsoFor...)
		}
		if in.Category != nil {
			c.Category = string(*in.Category)
		}
		if in.Tags != nil {
			c.Tags = *in.Tags
		}
		if in.Url != nil {
			c.URL = *in.Url
		}
		if in.BlobId != nil {
			c.BlobID = *in.BlobId
		}
		if in.Notes != nil {
			c.Notes = *in.Notes
		}
		d, err := ms.AddDocument(r.Context(), a, c)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiDocument(d))
	}))
	mux.HandleFunc("PUT "+base+"/{assetId}/documents/{documentId}/link", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in LinkMaintenanceDocumentRequest
		if !decode(w, r, &in) {
			return
		}
		d, err := ms.LinkDocument(r.Context(), a, r.PathValue("documentId"), r.PathValue("assetId"), in.BaseRevision, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiDocument(d))
	}))
	mux.HandleFunc("DELETE "+base+"/{assetId}/documents/{documentId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		if err := ms.RemoveDocument(r.Context(), a, r.PathValue("documentId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("GET "+base+"/{assetId}/card", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		c, err := ms.Card(r.Context(), a, r.PathValue("assetId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiCard(c))
	}))
	mux.HandleFunc("PUT "+base+"/{assetId}/card", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in SaveVehicleCardRequest
		if !decode(w, r, &in) {
			return
		}
		fs := make([]maintenance.CardField, 0, len(in.Fields))
		for _, f := range in.Fields {
			fs = append(fs, maintenance.CardField{ID: f.Id, Label: f.Label, Value: f.Value, Sensitive: f.Sensitive, OnCard: f.OnCard, OnSheet: f.OnSheet})
		}
		c, err := ms.SaveCard(r.Context(), a, r.PathValue("assetId"), fs, in.BaseRevision, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiCard(c))
	}))
	mux.HandleFunc("GET "+base+"/{assetId}/fuel", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		asset := r.PathValue("assetId")
		fs, err := ms.Fills(r.Context(), a, asset)
		if err != nil {
			fail(w, err)
			return
		}
		e, err := ms.FuelEconomy(r.Context(), a, asset)
		if err != nil {
			fail(w, err)
			return
		}
		out := FuelLog{Fills: make([]FillUp, 0, len(fs)), Intervals: make([]FuelInterval, 0, len(e.Intervals)), Note: e.Note}
		for _, f := range fs {
			out.Fills = append(out.Fills, apiFill(f))
		}
		for _, iv := range e.Intervals {
			out.Intervals = append(out.Intervals, FuelInterval{From: iv.From, To: iv.To, Distance: iv.Distance, Unit: FuelIntervalUnit(iv.Unit), Litres: iv.Litres, Fills: iv.Fills, Rate: iv.Rate})
		}
		writeJSON(w, http.StatusOK, out)
	}))
	mux.HandleFunc("POST "+base+"/{assetId}/fuel", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in LogFillUpRequest
		if !decode(w, r, &in) {
			return
		}
		c := maintenance.FillInput{Asset: r.PathValue("assetId"), Quantity: in.Quantity, Unit: string(in.Unit), Full: in.Full, ChangeID: in.ChangeId}
		if in.Date != nil {
			c.Date = *in.Date
		}
		if in.Meter != nil {
			c.Meter = *in.Meter
		}
		if in.Reading != nil {
			c.Reading = *in.Reading
		}
		if in.TotalCents != nil {
			c.TotalCents = *in.TotalCents
		}
		if in.Currency != nil {
			c.Currency = *in.Currency
		}
		if in.Notes != nil {
			c.Notes = *in.Notes
		}
		f, err := ms.LogFill(r.Context(), a, c)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiFill(f))
	}))
	mux.HandleFunc("GET "+base+"/{assetId}/bin-days", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		bs, err := ms.BinDays(r.Context(), a, r.PathValue("assetId"))
		if err != nil {
			fail(w, err)
			return
		}
		out := BinDayList{BinDays: make([]BinDay, 0, len(bs))}
		for _, b := range bs {
			out.BinDays = append(out.BinDays, apiBinDay(b))
		}
		writeJSON(w, http.StatusOK, out)
	}))
	mux.HandleFunc("POST "+base+"/{assetId}/bin-days", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in AddBinDayRequest
		if !decode(w, r, &in) {
			return
		}
		c := maintenance.BinDayInput{Asset: r.PathValue("assetId"), Name: in.Name, Start: in.Start, Calendar: in.Calendar, Zone: in.Zone, ChangeID: in.ChangeId}
		if in.EveryWeeks != nil {
			c.EveryWeeks = *in.EveryWeeks
		}
		if in.ReminderMinutes != nil {
			c.ReminderMinutes = *in.ReminderMinutes
		}
		b, err := ms.AddBinDay(r.Context(), a, c)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiBinDay(b))
	}))
	mux.HandleFunc("PUT "+base+"/{assetId}/bin-days/{binDayId}/retire", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in RetireBinDayRequest
		if !decode(w, r, &in) {
			return
		}
		if err := ms.RetireBinDay(r.Context(), a, r.PathValue("assetId"), r.PathValue("binDayId"), in.BaseRevision, in.ChangeId); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("DELETE "+base+"/{assetId}/fuel/{fillId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		if err := ms.RemoveFill(r.Context(), a, r.PathValue("assetId"), r.PathValue("fillId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
}
