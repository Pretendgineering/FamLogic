package main

import (
	"bytes"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// Parents read a child's chats only when it's switched on for a child in them, by every way there
// is to read one, and the chat says so.
func TestChatSupervised(t *testing.T) {
	t.Parallel()
	f := newChatFamily(t)
	e := f.e
	photoTo := func(conv, token string) string {
		t.Helper()
		var pic, body bytes.Buffer
		png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 8, 8)))
		mw := multipart.NewWriter(&body)
		mw.WriteField("text", "secret plan")
		fw, _ := mw.CreateFormFile("photo", "x.png")
		fw.Write(pic.Bytes())
		mw.Close()
		req, _ := http.NewRequest("POST", e.srv.URL+"/api/chat/"+conv+"/messages", &body)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		resp, err := e.srv.Client().Do(req)
		if err != nil || resp.StatusCode != 200 {
			t.Fatalf("photo: %v %v", err, resp)
		}
		resp.Body.Close()
		all, _ := e.app.chat.Messages(conv, 0, 0, 0)
		return all[len(all)-1].Photo
	}
	as := func(token, method, path string, body any) (int, map[string]any) {
		e.cookie = nil
		if token == "" {
			e.cookie = f.owner
		}
		st, out := e.status(method, path, token, body)
		e.cookie = nil
		return st, out
	}
	chat := func(a, b string) string {
		t.Helper()
		id, err := e.app.chat.Direct(a, b)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	grown := chat(f.momID, f.dadID)
	if _, err := e.app.chat.Post(grown, f.momID, "grown-ups", ""); err != nil {
		t.Fatal(err)
	}
	teens := chat(f.teenID, f.momID)
	photo := photoTo(teens, f.teen)

	// Dad isn't in it; "" is the main admin's login.
	check := func(when string, reads bool) {
		t.Helper()
		for who, token := range map[string]string{"Dad": f.dad, "the main admin": ""} {
			base := "/api/chat"
			if token == "" {
				base = "/api/admin/chat"
			}
			_, list := as(token, "GET", base, nil)
			v := convIDs(list)[teens]
			if v == nil {
				t.Errorf("%s, %s: the chat isn't listed, so they can't pause it", when, who)
				continue
			}
			if (v["last"] != nil) != reads || (v["private"] == true) == reads || (v["supervised"] == true) != reads {
				t.Errorf("%s, %s: listed as %v", when, who, v)
			}
			st, got := as(token, "GET", base+"/"+teens+"/messages", nil)
			if msgs, _ := got["messages"].([]any); st != 200 || len(msgs) > 0 != reads {
				t.Errorf("%s, %s: reads %d %v", when, who, st, got)
			}
			if st, _ := as(token, "GET", "/api/chat-media/"+photo, nil); (st == 200) != reads {
				t.Errorf("%s, %s: the photo: %d", when, who, st)
			}
			if token != "" {
				if _, got := as(token, "GET", "/api/chat/search?q=secret", nil); len(got["messages"].([]any)) > 0 != reads {
					t.Errorf("%s, %s: search finds %v", when, who, got)
				}
			}
			// They can still manage it, and that answer doesn't show the last message either.
			for _, action := range []string{"pause", "resume"} {
				if st, got := as(token, "POST", base+"/"+teens+"/moderate", map[string]any{"action": action}); st != 200 || (got["last"] != nil) != reads {
					t.Errorf("%s, %s: %s: %d %v", when, who, action, st, got)
				}
			}
		}
		// The two in it are told.
		for _, token := range []string{f.teen, f.mom} {
			_, list := as(token, "GET", "/api/chat", nil)
			if v := convIDs(list)[teens]; v["supervised"] == true != reads || v["last"] == nil || v["private"] == true {
				t.Errorf("%s: someone in it sees %v", when, v)
			}
		}
	}
	set := func(on bool) {
		t.Helper()
		if st, out := as(f.mom, "PUT", "/api/members/"+f.teenID+"/kid", map[string]any{"features": map[string]bool{"chat_supervised": on}}); st != 200 {
			t.Fatalf("switch: %d %v", st, out)
		}
	}
	check("to start with", false)
	id := itoa(1)
	if all, _ := e.app.chat.Messages(teens, 0, 0, 0); len(all) > 0 {
		id = itoa(all[0].ID)
	}
	for _, x := range []struct{ token, base string }{{f.dad, "/api/chat/"}, {"", "/api/admin/chat/"}} {
		if st, _ := as(x.token, "DELETE", x.base+teens+"/messages/"+id, nil); st != 403 {
			t.Errorf("deleted a message they can't read: %d", st)
		}
	}
	set(true)
	check("switched on", true)
	set(false)
	check("switched off again", false)

	// The child can't change it themselves.
	if st, _ := as(f.teen, "PUT", "/api/members/"+f.teenID+"/kid", map[string]any{"features": map[string]bool{"chat_supervised": true}}); st < 400 {
		t.Errorf("a child changed it: %d", st)
	}
	// A younger child's are read from the start, and a teenager chatting with them is told.
	both := chat(f.kidID, f.teenID)
	_, list := as(f.teen, "GET", "/api/chat", nil)
	if v := convIDs(list)[both]; v["supervised"] != true {
		t.Errorf("the teenager isn't told: %v", v)
	}
	_, list = as(f.dad, "GET", "/api/chat", nil)
	if v := convIDs(list)[both]; v == nil || v["private"] == true {
		t.Errorf("Dad sees %v", v)
	}
	// Nobody is told that grown-ups' own chats, or the family's, are read.
	_, list = as(f.mom, "GET", "/api/chat", nil)
	for _, conv := range []string{grown, "family"} {
		if v := convIDs(list)[conv]; v["supervised"] == true || v["private"] == true {
			t.Errorf("%s: %v", conv, v)
		}
	}
	// A teenager's group still waits for a parent, who can say yes without reading it.
	_, g := as(f.teen, "POST", "/api/chat/groups", map[string]any{"name": "Band", "members": []string{f.dadID}})
	band := g["id"].(string)
	if g["status"] != ChatPending {
		t.Fatalf("group: %v", g)
	}
	if st, v := as(f.mom, "GET", "/api/chat/"+band+"/messages", nil); st != 200 || v["conversation"].(map[string]any)["status"] != ChatPending {
		t.Errorf("Mom can't open it to say yes: %d %v", st, v)
	}
	if st, _ := as(f.mom, "POST", "/api/chat/"+band+"/moderate", map[string]any{"action": "approve"}); st != 200 {
		t.Errorf("approve: %d", st)
	}
	// Apps know from this that the server keeps to it.
	_, info := as(f.teen, "GET", "/api/members?since=0", nil)
	features := []string{}
	for _, x := range info["server"].(map[string]any)["features"].([]any) {
		features = append(features, x.(string))
	}
	if !slices.Contains(features, "chat-supervision") {
		t.Errorf("features: %s", strings.Join(features, " "))
	}
}
