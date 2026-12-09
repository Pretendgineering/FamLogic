package main

// "Find shops, fuel stations and schools near home": the first time a family sets up
// a Home fence, FamLogic can offer fences for the places around it. It asks
// OpenStreetMap's Overpass service (OVERPASS_URL, or "off") for named shops, fuel
// stations and schools within a few kilometres; only the coordinates of the search
// center are sent. The family ticks the ones they want and each becomes a fence.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

var overpassURL = env("OVERPASS_URL", "https://overpass-api.de/api/interpreter") // a variable so tests can point it elsewhere

// overpassBackup is a second public Overpass server, asked when the default one refuses
// or is down (it's busy often). Not used when OVERPASS_URL names a server of your own.
var overpassBackup = func() string {
	if os.Getenv("OVERPASS_URL") != "" {
		return ""
	}
	return "https://overpass.private.coffee/api/interpreter"
}()

// overpassAnswer is what Overpass sends back: the places, and a remark when it gave up
// part way (it's busy, or the query ran out of time).
type overpassAnswer struct {
	Remark   string `json:"remark"`
	Elements []struct {
		Lat    float64 `json:"lat"`
		Lon    float64 `json:"lon"`
		Center *struct {
			Lat float64 `json:"lat"`
			Lon float64 `json:"lon"`
		} `json:"center"`
		Tags map[string]string `json:"tags"`
	} `json:"elements"`
}

// overpassAsk sends the query, with a User-Agent that says what's asking (public
// Overpass servers turn away anonymous clients), to the main server and the backup at
// the same time, and takes the first good answer (one busy server no longer makes the
// other wait its turn, so the whole look-around stays inside what a phone will wait for).
// A server that refuses, sends something that isn't places (busy public servers often
// answer 200 with an HTML error or "are you a robot" page) or gives up part way counts
// as not answering.
func overpassAsk(q string) (*overpassAnswer, error) {
	ctx, cancel := context.WithTimeout(context.Background(), overpassWait)
	defer cancel()
	type got struct {
		a   *overpassAnswer
		err error
	}
	urls := []string{}
	for _, u := range []string{overpassURL, overpassBackup} {
		if u != "" {
			urls = append(urls, u)
		}
	}
	out := make(chan got, len(urls))
	for _, u := range urls {
		go func(u string) {
			a, err := overpassOne(ctx, u, q)
			out <- got{a, err}
		}(u)
	}
	var last error
	for range urls {
		g := <-out
		if g.err == nil {
			return g.a, nil
		}
		if last == nil || ctx.Err() == nil {
			last = g.err
		}
	}
	if ctx.Err() != nil {
		return nil, errors.New("the map services are slow right now")
	}
	return nil, last
}

// overpassWait is how long looking around may take in all (a phone waits a little longer).
var overpassWait = 22 * time.Second

func overpassOne(ctx context.Context, u, q string) (*overpassAnswer, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(url.Values{"data": {q}}.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "FamLogic/"+version+" (self-hosted family app; https://github.com/Pretendgineering/FamLogic)")
	resp, err := nearbyHTTP.Do(req)
	if err != nil {
		return nil, errors.New("the map service didn't answer")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the map service answered %d (%s)", resp.StatusCode, http.StatusText(resp.StatusCode))
	}
	var a overpassAnswer
	switch err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&a); {
	case err != nil:
		return nil, errors.New("the map service is busy and sent a page instead of places")
	case len(a.Elements) == 0 && strings.Contains(a.Remark, "error"):
		return nil, errors.New("the map service is busy and gave up")
	}
	return &a, nil
}

type NearbyPlace struct {
	Name     string  `json:"name"`
	Lat      float64 `json:"lat"`
	Lon      float64 `json:"lon"`
	Kind     string  `json:"kind"`     // grocery, fuel or ""
	Category string  `json:"category"` // Shops, Fuel, Schools
	Metres   int     `json:"metres"`
}

var (
	nearbyMu    sync.Mutex
	nearbyCache = map[string]nearbyEntry{}
	nearbyHTTP  = &http.Client{Timeout: 25 * time.Second}
)

type nearbyEntry struct {
	at   time.Time
	list []NearbyPlace
}

func distanceM(aLat, aLon, bLat, bLon float64) float64 {
	dLat := (bLat - aLat) * 111_320
	dLon := (bLon - aLon) * 111_320 * math.Cos(aLat*math.Pi/180)
	return math.Hypot(dLat, dLon)
}

// GET /api/places/nearby?lat=&lon=&r=3000 (grown-ups): named shops, fuel stations and schools near a point.
func (s *Server) handleNearbyPlaces(w http.ResponseWriter, r *http.Request, me *Member) {
	if !isAdult(me) {
		writeError(w, http.StatusForbidden, "ask a grown-up")
		return
	}
	if strings.EqualFold(overpassURL, "off") || os.Getenv("OVERPASS_URL") == "off" {
		writeError(w, http.StatusNotFound, "looking around isn't switched on on this server")
		return
	}
	lat, e1 := strconv.ParseFloat(r.URL.Query().Get("lat"), 64)
	lon, e2 := strconv.ParseFloat(r.URL.Query().Get("lon"), 64)
	rad, _ := strconv.Atoi(r.URL.Query().Get("r"))
	if e1 != nil || e2 != nil || lat < -90 || lat > 90 || lon < -180 || lon > 180 {
		writeError(w, http.StatusBadRequest, "where? (lat and lon)")
		return
	}
	if rad < 500 || rad > 8000 {
		rad = 3000
	}
	key := fmt.Sprintf("%.3f,%.3f,%d", lat, lon, rad)
	nearbyMu.Lock()
	c, ok := nearbyCache[key]
	nearbyMu.Unlock()
	if ok && time.Since(c.at) < 24*time.Hour {
		writeJSON(w, http.StatusOK, map[string]any{"places": c.list})
		return
	}
	q := fmt.Sprintf(`[out:json][timeout:18];(nwr["shop"~"^(supermarket|convenience|grocery|greengrocer)$"](around:%d,%f,%f);nwr["amenity"="fuel"](around:%d,%f,%f);nwr["amenity"~"^(school|kindergarten)$"](around:%d,%f,%f););out center 120;`,
		rad, lat, lon, rad, lat, lon, rad, lat, lon)
	data, err := overpassAsk(q)
	if err != nil {
		writeError(w, http.StatusBadGateway, "couldn't look around: "+err.Error()+". Try again in a minute, or add fences on the map.")
		return
	}
	out := []NearbyPlace{}
	seen := map[string]bool{}
	for _, el := range data.Elements {
		name := strings.TrimSpace(el.Tags["name"])
		if name == "" {
			continue
		}
		la, lo := el.Lat, el.Lon
		if el.Center != nil {
			la, lo = el.Center.Lat, el.Center.Lon
		}
		if la == 0 && lo == 0 {
			continue
		}
		p := NearbyPlace{Name: name, Lat: la, Lon: lo, Metres: int(distanceM(lat, lon, la, lo))}
		switch {
		case el.Tags["amenity"] == "fuel":
			p.Kind, p.Category = "fuel", "Fuel"
		case el.Tags["amenity"] == "school" || el.Tags["amenity"] == "kindergarten":
			p.Category = "Schools"
		default:
			p.Kind, p.Category = "grocery", "Shops"
		}
		if k := p.Category + "|" + strings.ToLower(name) + fmt.Sprintf("|%d", p.Metres/150); seen[k] {
			continue
		} else {
			seen[k] = true
		}
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Metres < out[j].Metres })
	// Twelve of each at most, the nearest first.
	per := map[string]int{}
	list := []NearbyPlace{}
	for _, p := range out {
		if per[p.Category] < 12 {
			per[p.Category]++
			list = append(list, p)
		}
	}
	nearbyMu.Lock()
	nearbyCache[key] = nearbyEntry{at: time.Now(), list: list}
	nearbyMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"places": list})
}
