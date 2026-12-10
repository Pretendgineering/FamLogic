package main

// Suggest Fences: around a family's Home fence, FamLogic can suggest fences for one kind of
// place at a time (pharmacies, parks, gas stations…) within a chosen distance. It asks
// OpenStreetMap's Overpass service (OVERPASS_URL, or "off"); only the coordinates of the
// search center are sent. Nothing becomes a fence until someone adds it.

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
	"slices"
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
	reasons := []string{}
	for range urls {
		g := <-out
		if g.err == nil {
			return g.a, nil
		}
		if ctx.Err() == nil && !slices.Contains(reasons, g.err.Error()) {
			reasons = append(reasons, g.err.Error())
		}
	}
	if ctx.Err() != nil {
		return nil, errors.New("the map services are slow right now")
	}
	// Each server's own reason (they often differ: one busy, the other turning apps away).
	return nil, errors.New(strings.Join(reasons, "; "))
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
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, errors.New("the map service stopped part way")
	}
	var a overpassAnswer
	switch err := json.Unmarshal(body, &a); {
	case err != nil:
		return nil, errors.New(pageReason(string(body)))
	case len(a.Elements) == 0 && strings.Contains(a.Remark, "error"):
		if strings.Contains(a.Remark, "timed out") || strings.Contains(a.Remark, "timeout") {
			return nil, errors.New("the map service is busy and ran out of time")
		}
		return nil, errors.New("the map service is busy and gave up")
	}
	return &a, nil
}

// pageReason says what a web page sent in place of places means. Busy public Overpass
// servers answer 200 with an HTML page: a rate limit, a timeout, or a check for robots
// (which an app can't pass, so that server isn't usable from here).
func pageReason(page string) string {
	p := strings.ToLower(page)
	switch {
	case strings.Contains(p, "rate_limited") || strings.Contains(p, "too many requests"):
		return "the map service is busy: too many requests from this server just now"
	case strings.Contains(p, "timeout") || strings.Contains(p, "timed out"):
		return "the map service is busy and ran out of time"
	case strings.Contains(p, "robot") || strings.Contains(p, "captcha") || strings.Contains(p, "anubis") || strings.Contains(p, "challenge"):
		return "the map service is busy and asked whether we're a robot, which an app can't answer"
	}
	return "the map service is busy and sent a web page instead of places"
}

type NearbyPlace struct {
	Name     string  `json:"name"`
	Lat      float64 `json:"lat"`
	Lon      float64 `json:"lon"`
	Kind     string  `json:"kind"`     // grocery, fuel or ""
	Category string  `json:"category"` // the fence group it would go in: Shops, Fuel, Schools…
	Metres   int     `json:"metres"`
}

// placeKind is one kind of place to suggest fences for: what to ask OpenStreetMap for
// (Overpass tag filters, each "[key=value]" or "[key~regex]"), the group its fences go in,
// and the fence kind the app knows ("grocery" for the shopping list, "fuel" for fill-ups).
type placeKind struct {
	ID, Name, Group, Category, Kind string
	Filters                         []string
}

// PlaceKinds are the kinds of place Suggest Fences looks for, one at a time.
var PlaceKinds = []placeKind{
	{"grocery", "Groceries and supermarkets", "Shopping", "Shops", "grocery", []string{`["shop"~"^(supermarket|grocery|greengrocer)$"]`}},
	{"pharmacy", "Pharmacies", "Shopping", "Health", "", []string{`["amenity"="pharmacy"]`, `["shop"="chemist"]`}},
	{"convenience", "Convenience stores", "Shopping", "Shops", "grocery", []string{`["shop"="convenience"]`}},
	{"mall", "Shopping centres", "Shopping", "Shops", "", []string{`["shop"~"^(mall|department_store)$"]`}},
	{"fuel", "Gas stations", "Getting around", "Fuel", "fuel", []string{`["amenity"="fuel"]`}},
	{"charging", "EV chargers", "Getting around", "Fuel", "", []string{`["amenity"="charging_station"]`}},
	{"transit", "Transit stations", "Getting around", "Transit", "", []string{`["railway"="station"]`, `["amenity"="bus_station"]`, `["public_transport"="station"]`}},
	{"parking", "Parking", "Getting around", "Parking", "", []string{`["amenity"="parking"]`}},
	{"airport", "Airports", "Getting around", "Travel", "", []string{`["aeroway"="aerodrome"]["iata"]`}},
	{"school", "Schools", "Learning", "Schools", "", []string{`["amenity"="school"]`}},
	{"daycare", "Daycares and nurseries", "Learning", "Schools", "", []string{`["amenity"~"^(kindergarten|childcare)$"]`}},
	{"college", "Colleges and universities", "Learning", "Schools", "", []string{`["amenity"~"^(college|university)$"]`}},
	{"library", "Libraries", "Learning", "Libraries", "", []string{`["amenity"="library"]`}},
	{"playground", "Playgrounds", "Learning", "Parks", "", []string{`["leisure"="playground"]`}},
	{"park", "Parks", "Outdoors and sport", "Parks", "", []string{`["leisure"="park"]`}},
	{"trail", "Trails", "Outdoors and sport", "Parks", "", []string{`["route"="hiking"]`, `["leisure"="nature_reserve"]`}},
	{"sports", "Sports fields", "Outdoors and sport", "Sport", "", []string{`["leisure"~"^(pitch|sports_centre|stadium)$"]`}},
	{"gym", "Gyms", "Outdoors and sport", "Sport", "", []string{`["leisure"="fitness_centre"]`}},
	{"community", "Community centres", "Outdoors and sport", "Community", "", []string{`["amenity"="community_centre"]`}},
	{"hospital", "Hospitals", "Health", "Health", "", []string{`["amenity"="hospital"]`}},
	{"clinic", "Clinics and doctors", "Health", "Health", "", []string{`["amenity"~"^(clinic|doctors)$"]`}},
	{"dentist", "Dentists", "Health", "Health", "", []string{`["amenity"="dentist"]`}},
	{"urgent", "Urgent care", "Health", "Health", "", []string{`["healthcare"="urgent_care"]`, `["urgent_care"="yes"]`}},
	{"restaurant", "Restaurants", "Food and fun", "Food", "", []string{`["amenity"~"^(restaurant|fast_food)$"]`}},
	{"cafe", "Cafés", "Food and fun", "Food", "", []string{`["amenity"="cafe"]`}},
	{"cinema", "Cinemas", "Food and fun", "Fun", "", []string{`["amenity"="cinema"]`}},
	{"fun", "Entertainment", "Food and fun", "Fun", "", []string{`["amenity"~"^(theatre|arts_centre)$"]`, `["leisure"~"^(bowling_alley|amusement_arcade|water_park|miniature_golf|trampoline_park)$"]`, `["tourism"~"^(zoo|aquarium|theme_park|museum)$"]`}},
	{"worship", "Places of worship", "Community", "Community", "", []string{`["amenity"="place_of_worship"]`}},
	{"post", "Post offices", "Community", "Community", "", []string{`["amenity"="post_office"]`}},
	{"government", "Government offices", "Community", "Community", "", []string{`["amenity"~"^(townhall|courthouse)$"]`, `["office"="government"]`}},
}

// commonKinds are what an older app's "look around" asks for: shops, fuel and schools.
var commonKinds = []string{"grocery", "convenience", "fuel", "school", "daycare"}

func placeKindByID(id string) *placeKind {
	for i := range PlaceKinds {
		if PlaceKinds[i].ID == id {
			return &PlaceKinds[i]
		}
	}
	return nil
}

// kindOf says which of the asked-for kinds a place OpenStreetMap sent back is.
func kindOf(tags map[string]string, asked []*placeKind) *placeKind {
	for _, k := range asked {
		for _, f := range k.Filters {
			if tagsMatch(tags, f) {
				return k
			}
		}
	}
	return asked[0]
}

// tagsMatch checks a place's tags against one filter like ["amenity"="fuel"] or
// ["shop"~"^(a|b)$"] or ["aeroway"="aerodrome"]["iata"].
func tagsMatch(tags map[string]string, filter string) bool {
	for _, part := range strings.Split(strings.Trim(filter, "[]"), "][") {
		key, val, eq := strings.Cut(part, "=")
		re := false
		if !eq {
			key, val, re = strings.Cut(part, "~")
			if !re {
				if _, ok := tags[strings.Trim(part, `"`)]; !ok {
					return false
				}
				continue
			}
		}
		got, ok := tags[strings.Trim(key, `"`)]
		if !ok {
			return false
		}
		val = strings.Trim(val, `"`)
		if re {
			opts := strings.TrimSuffix(strings.TrimPrefix(strings.TrimSuffix(strings.TrimPrefix(val, "^("), ")$"), "^"), "$")
			if !slices.Contains(strings.Split(opts, "|"), got) {
				return false
			}
		} else if got != val {
			return false
		}
	}
	return true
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

// GET /api/places/nearby?lat=&lon=&r=3000&kind=pharmacy (grown-ups): named places of one kind
// (PlaceKinds) within r metres of a point, nearest first. With no kind: shops, fuel and schools,
// as older apps ask. GET /api/places/kinds lists the kinds.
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
	if rad < 200 || rad > 25000 {
		rad = 3000
	}
	asked := []*placeKind{}
	if id := r.URL.Query().Get("kind"); id != "" {
		k := placeKindByID(id)
		if k == nil {
			writeError(w, http.StatusBadRequest, "no such kind of place")
			return
		}
		asked = append(asked, k)
	} else {
		for _, id := range commonKinds {
			asked = append(asked, placeKindByID(id))
		}
	}
	key := fmt.Sprintf("%.3f,%.3f,%d,%s", lat, lon, rad, r.URL.Query().Get("kind"))
	nearbyMu.Lock()
	c, ok := nearbyCache[key]
	nearbyMu.Unlock()
	if ok && time.Since(c.at) < 24*time.Hour {
		writeJSON(w, http.StatusOK, map[string]any{"places": c.list})
		return
	}
	// Only named places of the kinds asked for, so the query stays small (busy public servers
	// give up on big ones).
	parts := ""
	for _, k := range asked {
		for _, f := range k.Filters {
			parts += fmt.Sprintf(`nwr%s["name"](around:%d,%f,%f);`, f, rad, lat, lon)
		}
	}
	q := fmt.Sprintf(`[out:json][timeout:18];(%s);out center 80;`, parts)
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
		if p.Metres > rad+200 { // a big park or campus whose middle is further away
			continue
		}
		k := kindOf(el.Tags, asked)
		p.Kind, p.Category = k.Kind, k.Category
		if k := p.Category + "|" + strings.ToLower(name) + fmt.Sprintf("|%d", p.Metres/150); seen[k] {
			continue
		} else {
			seen[k] = true
		}
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Metres < out[j].Metres })
	// The nearest: twelve of each group when looking around generally, thirty of one kind.
	most := 12
	if len(asked) == 1 {
		most = 30
	}
	per := map[string]int{}
	list := []NearbyPlace{}
	for _, p := range out {
		if per[p.Category] < most {
			per[p.Category]++
			list = append(list, p)
		}
	}
	nearbyMu.Lock()
	nearbyCache[key] = nearbyEntry{at: time.Now(), list: list}
	nearbyMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"places": list})
}

// GET /api/places/kinds: the kinds of place Suggest Fences can look for, in their groups.
func (s *Server) handlePlaceKinds(w http.ResponseWriter, r *http.Request, me *Member) {
	out := []map[string]string{}
	for _, k := range PlaceKinds {
		out = append(out, map[string]string{"id": k.ID, "name": k.Name, "group": k.Group})
	}
	writeJSON(w, http.StatusOK, map[string]any{"kinds": out})
}
