package thereabouts

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"strconv"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/records"
)

// MaxExportDays is how many days one export may cover, so a request cannot ask for years at once.
const MaxExportDays = 93

// Export formats the person's own history, for a range of days, as GPX, KML or CSV. It is only ever the caller's
// own history (a person exports what is theirs; what someone else shared with you is for looking at, not for
// taking away), at full precision because it is theirs, and only what the keep period still holds. It returns
// the file and its content type and a file name.
func (s *Service) Export(ctx context.Context, a records.Actor, from, to, format string) ([]byte, string, string, error) {
	me, err := s.member(ctx, a)
	if err != nil {
		return nil, "", "", err
	}
	start, err := time.Parse("2006-01-02", from)
	if err != nil {
		return nil, "", "", ErrBad
	}
	end, err := time.Parse("2006-01-02", to)
	if err != nil || end.Before(start) {
		return nil, "", "", ErrBad
	}
	if int(end.Sub(start).Hours()/24)+1 > MaxExportDays {
		return nil, "", "", ErrBad
	}
	if format != "gpx" && format != "kml" && format != "csv" {
		return nil, "", "", ErrBad
	}
	var pts []Point
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		day, err := s.History(ctx, a, me, d.Format("2006-01-02"))
		if err != nil {
			return nil, "", "", err
		}
		pts = append(pts, day...)
	}
	name := "famlogic-history-" + from + "-to-" + to + "." + format
	var out bytes.Buffer
	switch format {
	case "csv":
		out.WriteString("time,latitude,longitude,accuracy_m\n")
		for _, p := range pts {
			fmt.Fprintf(&out, "%s,%s,%s,%s\n", p.At, num(p.Lat), num(p.Lng), num(p.AccuracyM))
		}
		return out.Bytes(), "text/csv; charset=utf-8", name, nil
	case "gpx":
		out.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
		out.WriteString(`<gpx version="1.1" creator="FamLogic" xmlns="http://www.topografix.com/GPX/1/1"><trk><name>`)
		xml.EscapeText(&out, []byte("FamLogic history "+from+" to "+to))
		out.WriteString("</name><trkseg>\n")
		for _, p := range pts {
			fmt.Fprintf(&out, `<trkpt lat="%s" lon="%s"><time>%s</time></trkpt>`+"\n", num(p.Lat), num(p.Lng), isoTime(p.At))
		}
		out.WriteString("</trkseg></trk></gpx>\n")
		return out.Bytes(), "application/gpx+xml", name, nil
	default:
		out.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
		out.WriteString(`<kml xmlns="http://www.opengis.net/kml/2.2"><Document><name>`)
		xml.EscapeText(&out, []byte("FamLogic history "+from+" to "+to))
		out.WriteString("</name><Placemark><name>Track</name><LineString><coordinates>\n")
		for _, p := range pts {
			fmt.Fprintf(&out, "%s,%s,0\n", num(p.Lng), num(p.Lat))
		}
		out.WriteString("</coordinates></LineString></Placemark></Document></kml>\n")
		return out.Bytes(), "application/vnd.google-earth.kml+xml", name, nil
	}
}

func num(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// isoTime puts a stored time into the RFC 3339 form GPX wants.
func isoTime(at string) string {
	if t, err := time.Parse(time.RFC3339Nano, at); err == nil {
		return t.UTC().Format("2006-01-02T15:04:05Z")
	}
	return at
}
