package main

// "Find shops, fuel stations and schools near home": the first time a family sets up
// a Home fence, FamLogic can offer fences for the places around it. It asks
// OpenStreetMap's Overpass service (OVERPASS_URL, or "off") for named shops, fuel
// stations and schools within a few kilometres; only the coordinates of the search
// center are sent. The family ticks the ones they want and each becomes a fence.

import (
	"encoding/json"
	"fmt"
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
	q := fmt.Sprintf(`[out:json][timeout:20];(nwr["shop"~"^(supermarket|convenience|grocery|greengrocer)$"](around:%d,%f,%f);nwr["amenity"="fuel"](around:%d,%f,%f);nwr["amenity"~"^(school|kindergarten)$"](around:%d,%f,%f););out center 120;`,
		rad, lat, lon, rad, lat, lon, rad, lat, lon)
	resp, err := nearbyHTTP.PostForm(overpassURL, url.Values{"data": {q}})
	if err != nil {
		writeError(w, http.StatusBadGateway, "couldn't look around: "+err.Error())
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		writeError(w, http.StatusBadGateway, "the map service is busy; try again in a minute")
		return
	}
	var data struct {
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
	if err := json.NewDecoder(http.MaxBytesReader(w, resp.Body, 4<<20)).Decode(&data); err != nil {
		writeError(w, http.StatusBadGateway, "the map service sent something odd")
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
