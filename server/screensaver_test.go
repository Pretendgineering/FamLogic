package main

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestScreensaverPhotos(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 64)...)
	post := func(token string) int {
		req, _ := http.NewRequest("POST", e.srv.URL+"/api/display/photos?name=beach.png", bytes.NewReader(png))
		req.Header.Set("Authorization", "Bearer "+token)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if post(f.kid) != 403 || post(f.mom) != 200 {
		t.Fatal("photo upload rules")
	}
	_, b := e.status("GET", "/api/display/board", f.kid, nil)
	photos := b["photos"].([]any)
	if len(photos) != 1 {
		t.Fatalf("photos: %v", photos)
	}
	id := photos[0].(map[string]any)["id"].(string)
	if st, _ := e.status("DELETE", "/api/display/photos/"+id, f.mom, nil); st != 204 {
		t.Fatalf("delete: %d", st)
	}
}

func TestResolveStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/feed":
			w.Header().Set("Content-Type", "application/rss+xml")
			w.Write([]byte(`<rss><channel><item><enclosure url="https://example.com/a.jpg" type="image/jpeg"/></item><item><description>&lt;img src="https://example.com/b.jpg"&gt;</description></item></channel></rss>`))
		case "/page":
			w.Write([]byte(`<html><img src="/c.jpg"><img src="/logo.svg"></html>`))
		case "/api/shared-links/me":
			w.Write([]byte(`{"assets":[{"id":"x1","type":"IMAGE"},{"id":"v1","type":"VIDEO"}]}`))
		default:
			w.Header().Set("Content-Type", "image/jpeg")
			w.Write([]byte{0xff, 0xd8})
		}
	}))
	defer srv.Close()
	if p, _ := resolveStream(srv.URL + "/feed"); len(p) != 2 {
		t.Fatalf("feed: %v", p)
	}
	if p, _ := resolveStream(srv.URL + "/page"); len(p) != 1 || p[0] != srv.URL+"/c.jpg" {
		t.Fatalf("page: %v", p)
	}
	if p, _ := resolveStream(srv.URL + "/share/abc"); len(p) != 1 {
		t.Fatalf("immich: %v", p)
	}
	if p, _ := resolveStream(srv.URL + "/cam.jpg"); len(p) != 1 {
		t.Fatalf("image: %v", p)
	}
}

// Newer Immich servers don't list an album's photos in its shared link; they come from the
// album's timeline. Older ones want a bucket size and answer with a list of assets.
func TestImmichAlbumFromTimeline(t *testing.T) {
	for _, older := range []bool{false, true} {
		var asked []string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			asked = append(asked, r.URL.Path)
			q := r.URL.Query()
			if q.Get("key") != "k1" && q.Get("slug") != "summer" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			if older && strings.HasPrefix(r.URL.Path, "/api/timeline/") && q.Get("size") != "MONTH" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			switch r.URL.Path {
			case "/api/shared-links/me":
				w.Write([]byte(`{"type":"ALBUM","album":{"id":"alb","albumName":"Big"},"assets":[]}`))
			case "/api/timeline/buckets":
				if q.Get("albumId") != "alb" {
					t.Errorf("buckets for %q", q.Get("albumId"))
				}
				var b []string
				for i := 1; i <= 30; i++ {
					b = append(b, fmt.Sprintf(`{"timeBucket":"2024-%02d-01","count":100}`, i))
				}
				w.Write([]byte("[" + strings.Join(b, ",") + "]"))
			case "/api/timeline/bucket":
				month := q.Get("timeBucket")
				if month == "" {
					t.Error("no timeBucket")
				}
				var ids, img, rows []string
				for i := range 100 {
					id := fmt.Sprintf("%s-%d", month, i)
					ids, img = append(ids, `"`+id+`"`), append(img, fmt.Sprint(i%4 != 0))
					typ := "IMAGE"
					if i%4 == 0 {
						typ = "VIDEO"
					}
					rows = append(rows, fmt.Sprintf(`{"id":%q,"type":%q}`, id, typ))
				}
				if older {
					w.Write([]byte("[" + strings.Join(rows, ",") + "]"))
				} else {
					w.Write([]byte(`{"id":[` + strings.Join(ids, ",") + `],"isImage":[` + strings.Join(img, ",") + `]}`))
				}
			}
		}))
		p, err := resolveStream(srv.URL + "/share/k1")
		if err != nil {
			t.Fatalf("older=%v: %v", older, err)
		}
		// 30 months × 75 photos: a fair sample of at most immichPhotoCap, no videos.
		if len(p) != immichPhotoCap {
			t.Fatalf("older=%v: %d photos", older, len(p))
		}
		months := map[string]bool{}
		for _, u := range p {
			if !strings.HasPrefix(u, srv.URL+"/api/assets/") || !strings.HasSuffix(u, "/thumbnail?size=preview&key=k1") {
				t.Fatalf("link: %s", u)
			}
			id := strings.TrimSuffix(strings.TrimPrefix(u, srv.URL+"/api/assets/"), "/thumbnail?size=preview&key=k1")
			if n := id[strings.LastIndex(id, "-")+1:]; n == "0" || n == "4" {
				t.Fatalf("a video: %s", id)
			}
			months[id[:7]] = true
		}
		if len(months) < 10 {
			t.Fatalf("only %d months used", len(months))
		}
		// A slug link (…/s/name) works the same way.
		if p, err := resolveStream(srv.URL + "/s/summer"); err != nil || len(p) == 0 || !strings.HasSuffix(p[0], "&slug=summer") {
			t.Fatalf("slug: %v %v", err, p)
		}
		srv.Close()
	}
}
