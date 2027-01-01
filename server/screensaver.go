package main

// The TV's screen saver: the family's photos (uploaded on the console, a whole folder
// at a time if you like), or pictures from a link (an Immich shared album, an RSS or
// Atom feed of photos, a web page's pictures, or one image that changes, like a
// webcam), as well as FamLogic's own family clock and themes, which need nothing here.

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// DisplayPhoto is one photo in the family's screen saver album.
type DisplayPhoto struct {
	ID    string `json:"id"`
	Name  string `json:"name,omitempty"`
	Added int64  `json:"added"`
}

const maxDisplayPhotos = 500

func (s *Server) displayPhotoPath(id string) string {
	return filepath.Join(filepath.Dir(s.store.path), "display", "photos", id+".img")
}

var photoIDRe = regexp.MustCompile(`^p[0-9a-f]{10}$`)

// POST /api/display/photos (the picture's bytes; ?name=): adds a photo (parents).
func (s *Server) handleAddDisplayPhoto(w http.ResponseWriter, r *http.Request, me *Member) {
	if !me.may("display/control") {
		writeError(w, http.StatusForbidden, "parents choose the TV's photos")
		return
	}
	if len(s.store.Display().Photos) >= maxDisplayPhotos {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("the album holds %d photos; remove some first", maxDisplayPhotos))
		return
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, 12<<20+1))
	if err != nil || len(data) == 0 || len(data) > 12<<20 {
		writeError(w, http.StatusBadRequest, "a photo of 12 MB at most")
		return
	}
	if t := http.DetectContentType(data); t != "image/png" && t != "image/jpeg" && t != "image/webp" && t != "image/gif" {
		writeError(w, http.StatusBadRequest, "a PNG, JPEG, WebP or GIF picture")
		return
	}
	p := DisplayPhoto{ID: "p" + randomHex(5), Name: strings.TrimSpace(r.URL.Query().Get("name")), Added: time.Now().UnixMilli()}
	if len(p.Name) > 120 {
		p.Name = p.Name[:120]
	}
	path := s.displayPhotoPath(p.ID)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil || os.WriteFile(path, data, 0o644) != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save it")
		return
	}
	_ = s.store.updateDisplay(func(d *DisplayState) { d.Photos = append(d.Photos, p) })
	writeJSON(w, http.StatusOK, p)
}

// DELETE /api/display/photos/{id} (parents).
func (s *Server) handleDeleteDisplayPhoto(w http.ResponseWriter, r *http.Request, me *Member) {
	if !me.may("display/control") {
		writeError(w, http.StatusForbidden, "parents choose the TV's photos")
		return
	}
	id := r.PathValue("id")
	if !photoIDRe.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	_ = os.Remove(s.displayPhotoPath(id))
	_ = s.store.updateDisplay(func(d *DisplayState) {
		d.Photos = slices.DeleteFunc(d.Photos, func(p DisplayPhoto) bool { return p.ID == id })
	})
	w.WriteHeader(http.StatusNoContent)
}

// GET /api/display/photos/{id}: the photo.
func (s *Server) handleDisplayPhoto(w http.ResponseWriter, r *http.Request, me *Member) {
	id := r.PathValue("id")
	if !photoIDRe.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	data, err := os.ReadFile(s.displayPhotoPath(id))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", http.DetectContentType(data))
	w.Header().Set("Cache-Control", "private, max-age=86400")
	_, _ = w.Write(data)
}

// PUT /api/display/stream {url}: the photo link for the screen saver (parents; "" for none).
func (s *Server) handleSetDisplayStream(w http.ResponseWriter, r *http.Request, me *Member) {
	if !me.may("display/control") {
		writeError(w, http.StatusForbidden, "parents choose the TV's photos")
		return
	}
	var body struct {
		URL string `json:"url"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	link := strings.TrimSpace(body.URL)
	if link != "" {
		u, err := url.Parse(link)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			writeError(w, http.StatusBadRequest, "paste the album's link (it starts with https://)")
			return
		}
		if _, err := s.streamPictures(link, true); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	_ = s.store.updateDisplay(func(d *DisplayState) { d.Stream = link })
	writeJSON(w, http.StatusOK, map[string]any{"stream": link})
}

// GET /api/display/stream: the pictures behind the photo link, for the TV to show.
func (s *Server) handleDisplayStream(w http.ResponseWriter, r *http.Request, me *Member) {
	link := s.store.Display().Stream
	if link == "" {
		writeJSON(w, http.StatusOK, map[string]any{"pictures": []string{}})
		return
	}
	pics, err := s.streamPictures(link, false)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"pictures": []string{}, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"pictures": pics})
}

var (
	streamClient = &http.Client{Timeout: 20 * time.Second}
	streamCache  = struct {
		sync.Mutex
		link string
		at   time.Time
		pics []string
	}{}
	immichShareRe = regexp.MustCompile(`^(https?://[^/]+)/(share|s)/([A-Za-z0-9_\-]+)`)
	imgSrcRe      = regexp.MustCompile(`(?i)<img[^>]+src=["']([^"']+)["']`)
	ogImageRe     = regexp.MustCompile(`(?i)<meta[^>]+property=["']og:image["'][^>]+content=["']([^"']+)["']`)
)

// streamPictures lists a photo link's pictures (cached for 30 minutes; fresh when checking a new link).
func (s *Server) streamPictures(link string, fresh bool) ([]string, error) {
	streamCache.Lock()
	if !fresh && streamCache.link == link && time.Since(streamCache.at) < 30*time.Minute {
		pics := streamCache.pics
		streamCache.Unlock()
		return pics, nil
	}
	streamCache.Unlock()
	pics, err := resolveStream(link)
	if err != nil {
		return nil, err
	}
	if len(pics) == 0 {
		return nil, errors.New("no pictures found at that link")
	}
	if len(pics) > 1000 {
		pics = pics[:1000]
	}
	streamCache.Lock()
	streamCache.link, streamCache.at, streamCache.pics = link, time.Now(), pics
	streamCache.Unlock()
	return pics, nil
}

func streamGet(u string) (*http.Response, error) {
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "FamLogic screen saver")
	res, err := streamClient.Do(req)
	if err != nil {
		return nil, errors.New("couldn't reach that link")
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, fmt.Errorf("that link answered %d", res.StatusCode)
	}
	return res, nil
}

// resolveStream understands an Immich shared link, an RSS/Atom/media feed, a web
// page (its pictures), or a single picture (shown, and fetched again, as it is).
func resolveStream(link string) ([]string, error) {
	if m := immichShareRe.FindStringSubmatch(link); m != nil {
		auth := "key=" + url.QueryEscape(m[3])
		if m[2] == "s" {
			auth = "slug=" + url.QueryEscape(m[3])
		}
		return immichShare(m[1], auth)
	}
	res, err := streamGet(link)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	ct := strings.ToLower(res.Header.Get("Content-Type"))
	if strings.HasPrefix(ct, "image/") {
		return []string{link}, nil
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return nil, errors.New("the download didn't finish")
	}
	base, _ := url.Parse(link)
	abs := func(u string) string {
		if p, err := base.Parse(strings.TrimSpace(u)); err == nil && (p.Scheme == "http" || p.Scheme == "https") {
			return p.String()
		}
		return ""
	}
	out := []string{}
	add := func(u string) {
		if a := abs(u); a != "" && !slices.Contains(out, a) {
			out = append(out, a)
		}
	}
	text := string(b)
	if strings.Contains(ct, "xml") || strings.Contains(text[:min(len(text), 400)], "<rss") || strings.Contains(text[:min(len(text), 400)], "<feed") {
		for _, u := range feedPictures(b) {
			add(u)
		}
		return out, nil
	}
	for _, m := range ogImageRe.FindAllStringSubmatch(text, -1) {
		add(m[1])
	}
	for _, m := range imgSrcRe.FindAllStringSubmatch(text, -1) {
		if l := strings.ToLower(m[1]); strings.Contains(l, ".svg") || strings.Contains(l, "icon") || strings.Contains(l, "logo") || strings.HasPrefix(l, "data:") {
			continue
		}
		add(m[1])
	}
	return out, nil
}

// feedPictures pulls picture links from an RSS or Atom feed: enclosures, media:content,
// media:thumbnail and <img> in the descriptions.
func feedPictures(b []byte) []string {
	out := []string{}
	dec := xml.NewDecoder(strings.NewReader(string(b)))
	dec.Strict = false
	for {
		t, err := dec.Token()
		if err != nil {
			break
		}
		switch el := t.(type) {
		case xml.StartElement:
			attr := func(name string) string {
				for _, a := range el.Attr {
					if a.Name.Local == name {
						return a.Value
					}
				}
				return ""
			}
			switch el.Name.Local {
			case "enclosure", "content", "thumbnail":
				typ := attr("type")
				if u := attr("url"); u != "" && (typ == "" || strings.HasPrefix(typ, "image/") || el.Name.Local == "thumbnail") {
					out = append(out, u)
				}
			case "link":
				if strings.HasPrefix(attr("type"), "image/") {
					out = append(out, attr("href"))
				}
			}
		case xml.CharData:
			for _, m := range imgSrcRe.FindAllStringSubmatch(string(el), -1) {
				out = append(out, m[1])
			}
		}
	}
	return out
}

// immichPhotoCap is how many photos of a big album the screen saver keeps at a time (a fair
// sample, drawn again when the 30-minute cache runs out).
const immichPhotoCap = 1000

type immichAsset struct {
	ID   string `json:"id"`
	Type string `json:"type"`
}

// immichShare lists a shared Immich album's photos as preview links the TV can load. auth is
// "key=…" (a …/share/… link) or "slug=…" (a …/s/… link). Older Immich servers list an album's
// photos in the link's answer; newer ones don't, and they come from the album's timeline, a
// month at a time, until there are enough.
func immichShare(host, auth string) ([]string, error) {
	res, err := streamGet(host + "/api/shared-links/me?" + auth)
	if err != nil {
		return nil, err
	}
	var share struct {
		Assets []immichAsset `json:"assets"`
		Album  *struct {
			ID     string        `json:"id"`
			Assets []immichAsset `json:"assets"`
		} `json:"album"`
	}
	err = json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(&share)
	res.Body.Close()
	if err != nil {
		return nil, errors.New("that doesn't look like an Immich shared link")
	}
	var ids []string
	addAssets := func(list []immichAsset) {
		for _, a := range list {
			if a.ID != "" && (a.Type == "" || a.Type == "IMAGE") {
				ids = append(ids, a.ID)
			}
		}
	}
	addAssets(share.Assets)
	if share.Album != nil {
		addAssets(share.Album.Assets)
		if len(ids) == 0 && share.Album.ID != "" {
			if ids, err = immichAlbumPhotos(host, auth, share.Album.ID); err != nil {
				return nil, err
			}
		}
	}
	rand.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
	if len(ids) > immichPhotoCap {
		ids = ids[:immichPhotoCap]
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, fmt.Sprintf("%s/api/assets/%s/thumbnail?size=preview&%s", host, url.PathEscape(id), auth))
	}
	return out, nil
}

// immichAlbumPhotos reads an album's photo ids from its timeline: the months in a random
// order, until immichPhotoCap photos (newer servers answer in columns, older ones, which also
// want a bucket size, with a list of assets).
func immichAlbumPhotos(host, auth, album string) ([]string, error) {
	q := "albumId=" + url.QueryEscape(album) + "&" + auth
	get := func(path, more string, v any) error {
		res, err := streamGet(host + path + "?" + more + q)
		if err != nil && strings.HasSuffix(err.Error(), " 400") {
			res, err = streamGet(host + path + "?size=MONTH&" + more + q)
		}
		if err != nil {
			return err
		}
		defer res.Body.Close()
		if err := json.NewDecoder(io.LimitReader(res.Body, 32<<20)).Decode(v); err != nil {
			return errors.New("Immich answered with something unexpected")
		}
		return nil
	}
	var months []struct {
		TimeBucket string `json:"timeBucket"`
		Count      int    `json:"count"`
	}
	if err := get("/api/timeline/buckets", "", &months); err != nil {
		return nil, err
	}
	rand.Shuffle(len(months), func(i, j int) { months[i], months[j] = months[j], months[i] })
	ids := []string{}
	for _, m := range months {
		if m.Count <= 0 || len(ids) >= immichPhotoCap {
			continue
		}
		var raw json.RawMessage
		if err := get("/api/timeline/bucket", "timeBucket="+url.QueryEscape(m.TimeBucket)+"&", &raw); err != nil {
			return nil, err
		}
		var cols struct {
			ID      []string `json:"id"`
			IsImage []bool   `json:"isImage"`
		}
		var rows []immichAsset
		switch {
		case json.Unmarshal(raw, &cols) == nil && cols.ID != nil:
			for i, id := range cols.ID {
				if i >= len(cols.IsImage) || cols.IsImage[i] {
					ids = append(ids, id)
				}
			}
		case json.Unmarshal(raw, &rows) == nil:
			for _, a := range rows {
				if a.ID != "" && (a.Type == "" || a.Type == "IMAGE") {
					ids = append(ids, a.ID)
				}
			}
		}
	}
	return ids, nil
}
