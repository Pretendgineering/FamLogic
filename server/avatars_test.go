package main

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"testing"
)

// A picture as someone's icon: cropped square, served to the family, removable.
func TestAvatars(t *testing.T) {
	f := newChatFamily(t)
	e := f.e

	img := image.NewRGBA(image.Rect(0, 0, 900, 600))
	for x := 0; x < 900; x++ {
		for y := 0; y < 600; y++ {
			img.Set(x, y, color.RGBA{uint8(x / 4), 90, 160, 255})
		}
	}
	var pic bytes.Buffer
	png.Encode(&pic, img)

	send := func(method, path, token string, body []byte) (int, []byte) {
		req, _ := http.NewRequest(method, e.srv.URL+path, bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "image/png")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, b
	}

	if st, b := send("POST", "/api/me/photo", f.mom, pic.Bytes()); st != 200 || !bytes.Contains(b, []byte(`"photo":"`)) {
		t.Fatalf("upload: %d %s", st, b)
	}
	// Everyone in the family sees it in the member list, and can load it.
	_, list := e.status("GET", "/api/members", f.teen, nil)
	var version string
	for _, m := range list["members"].([]any) {
		if mm := m.(map[string]any); mm["id"] == f.momID {
			version, _ = mm["photo"].(string)
		}
	}
	if version == "" {
		t.Fatalf("no photo version in %v", list)
	}
	st, b := send("GET", "/api/avatars/"+f.momID+"?v="+version, f.teen, nil)
	if st != 200 {
		t.Fatalf("get: %d", st)
	}
	got, err := jpeg.Decode(bytes.NewReader(b))
	if err != nil || got.Bounds().Dx() != avatarSide || got.Bounds().Dy() != avatarSide {
		t.Fatalf("not a %d square jpeg: %v %v", avatarSide, err, got)
	}
	// Younger children can't set their own; nonsense isn't a picture; odd ids aren't paths.
	if st, _ := send("POST", "/api/me/photo", f.kid, pic.Bytes()); st != 403 {
		t.Fatalf("younger child upload: %d", st)
	}
	if st, _ := send("POST", "/api/me/photo", f.dad, []byte("hello")); st != 400 {
		t.Fatalf("not a picture: %d", st)
	}
	if st, _ := send("GET", "/api/avatars/..%2Fstate", f.teen, nil); st != 404 {
		t.Fatalf("odd id: %d", st)
	}
	// Taking it away.
	if st, b := send("DELETE", "/api/me/photo", f.mom, nil); st != 200 || bytes.Contains(b, []byte(`"photo"`)) {
		t.Fatalf("remove: %d %s", st, b)
	}
	if st, _ := send("GET", "/api/avatars/"+f.momID, f.teen, nil); st != 404 {
		t.Fatalf("after remove: %d", st)
	}
}
