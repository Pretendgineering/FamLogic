package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"testing"
)

// A photo as the family chat's icon: parents set it, anyone in the chat sees it, a child can't
// change it, and taking it off goes back to the initial.
func TestChatPhotoIcon(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "chat": true}, "setupDone": true})
	e.cookie = nil
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	img.Set(1, 1, color.RGBA{200, 50, 50, 255})
	var pic bytes.Buffer
	png.Encode(&pic, img)
	put := func(tok string) int {
		req, _ := http.NewRequest("PUT", e.srv.URL+"/api/chat/"+ConvFamily+"/photo", bytes.NewReader(pic.Bytes()))
		req.Header.Set("Authorization", "Bearer "+tok)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if st := put(f.kid); st != 403 {
		t.Fatalf("a child set the family chat's photo: %d", st)
	}
	if st := put(f.mom); st != 200 {
		t.Fatalf("mom setting it: %d", st)
	}
	_, list := e.status("GET", "/api/chat", f.dad, nil)
	var photo any
	for _, c := range list["conversations"].([]any) {
		if c.(map[string]any)["kind"] == ConvFamily {
			photo = c.(map[string]any)["photo"]
		}
	}
	if photo == nil || photo == "" {
		t.Fatalf("no photo on the family chat: %v", list)
	}
	req, _ := http.NewRequest("GET", e.srv.URL+"/api/chat/"+ConvFamily+"/photo", nil)
	req.Header.Set("Authorization", "Bearer "+f.teen)
	res, _ := http.DefaultClient.Do(req)
	res.Body.Close()
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/jpeg" {
		t.Fatalf("teen getting it: %d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
	if st, _ := e.status("DELETE", "/api/chat/"+ConvFamily+"/photo", f.dad, nil); st != 200 {
		t.Fatalf("dad taking it off: %d", st)
	}
	_, list = e.status("GET", "/api/chat", f.mom, nil)
	for _, c := range list["conversations"].([]any) {
		if c.(map[string]any)["kind"] == ConvFamily && c.(map[string]any)["photo"] != nil {
			t.Fatalf("still a photo: %v", c)
		}
	}
}
