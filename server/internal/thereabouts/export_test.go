package thereabouts

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestAPersonExportsOnlyTheirOwnHistoryInThreeFormats(t *testing.T) {
	f, ctx := newFx(t)
	set := on(f, f.robinMem)
	set.History, set.HistoryViewers = true, []string{f.robinMem}
	if _, err := f.c.SetSettings(ctx, f.casey, set); err != nil {
		t.Fatal(err)
	}
	f.c.Report(ctx, f.casey, spot)
	*f.now = f.now.Add(time.Minute)
	f.c.Report(ctx, f.casey, Position{Lat: 51.51, Lng: -0.13, AccuracyM: 8})
	day := f.now.Format("2006-01-02")

	csv, ct, name, err := f.c.Export(ctx, f.casey, day, day, "csv")
	if err != nil || !strings.HasPrefix(ct, "text/csv") || !strings.HasSuffix(name, ".csv") {
		t.Fatalf("csv: %v %q %q", err, ct, name)
	}
	lines := strings.Split(strings.TrimSpace(string(csv)), "\n")
	if len(lines) != 3 || !strings.Contains(lines[1], num(spot.Lat)+","+num(spot.Lng)) {
		t.Fatalf("the owner exports their own points exactly: %q", csv)
	}
	gpx, _, _, err := f.c.Export(ctx, f.casey, day, day, "gpx")
	if err != nil || strings.Count(string(gpx), "<trkpt") != 2 || !strings.Contains(string(gpx), `lat="`+num(spot.Lat)+`" lon="`+num(spot.Lng)+`"`) {
		t.Fatalf("gpx: %v %s", err, gpx)
	}
	kml, _, _, err := f.c.Export(ctx, f.casey, day, day, "kml")
	if err != nil || !strings.Contains(string(kml), num(spot.Lng)+","+num(spot.Lat)+",0") {
		t.Fatalf("kml: %v %s", err, kml)
	}
	// Robin has the history grant and may look, but an export is only of one's own: his is empty.
	csv2, _, _, err := f.c.Export(ctx, f.robin, day, day, "csv")
	if err != nil || strings.Contains(string(csv2), "51.5") {
		t.Fatalf("an export carried someone else's history: %v %q", err, csv2)
	}
	// Bad requests.
	if _, _, _, err := f.c.Export(ctx, f.casey, day, day, "xlsx"); !errors.Is(err, ErrBad) {
		t.Fatalf("unknown format: %v", err)
	}
	if _, _, _, err := f.c.Export(ctx, f.casey, "2026-01-01", "2026-12-31", "csv"); !errors.Is(err, ErrBad) {
		t.Fatalf("a year at once should be refused: %v", err)
	}
	if _, _, _, err := f.c.Export(ctx, f.casey, day, "2000-01-01", "csv"); !errors.Is(err, ErrBad) {
		t.Fatalf("end before start: %v", err)
	}
}
