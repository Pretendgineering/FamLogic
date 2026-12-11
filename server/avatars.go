package main

// Photos as people's icons: a square picture in place of their emoji or initial,
// everywhere their icon shows. Kept in avatars/ in the data folder, one per
// person, cropped to a square and made small. Member.Photo changes with each new
// picture so apps know to fetch it again.

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"golang.org/x/image/draw"
)

const (
	avatarSide     = 320
	maxAvatarBytes = 15 << 20
)

func (s *Server) avatarDir() string { return filepath.Join(filepath.Dir(s.store.path), "avatars") }

// Member IDs are random letters, digits, "-" and "_" (see randomString).
var avatarID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func (s *Server) avatarPath(id string) (string, bool) {
	if !avatarID.MatchString(id) {
		return "", false
	}
	return filepath.Join(s.avatarDir(), id+".jpg"), true
}

// avatarJPEG crops a picture to its middle square and makes it small.
func avatarJPEG(data []byte) ([]byte, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, errors.New("not a picture we can read")
	}
	b := img.Bounds()
	side := min(b.Dx(), b.Dy())
	if side < 16 {
		return nil, errors.New("that picture is too small")
	}
	crop := image.Rect(b.Min.X+(b.Dx()-side)/2, b.Min.Y+(b.Dy()-side)/2, 0, 0)
	crop.Max = crop.Min.Add(image.Pt(side, side))
	out := min(side, avatarSide)
	dst := image.NewRGBA(image.Rect(0, 0, out, out))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, crop, draw.Src, nil)
	// The middle square turns with the picture, so it's turned upright once small.
	pic := upright(dst, jpegOrientation(data))
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, pic, &jpeg.Options{Quality: 85}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// readPicture takes the picture from a form ("photo") or a plain image body.
func readPicture(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxAvatarBytes+(1<<20))
	var data []byte
	var err error
	if ct := r.Header.Get("Content-Type"); len(ct) >= 19 && ct[:19] == "multipart/form-data" {
		if err = r.ParseMultipartForm(4 << 20); err == nil {
			f, _, ferr := r.FormFile("photo")
			if ferr != nil {
				writeError(w, http.StatusBadRequest, "send a picture")
				return nil, false
			}
			defer f.Close()
			data, err = io.ReadAll(f)
		}
	} else {
		data, err = io.ReadAll(r.Body)
	}
	if err != nil || len(data) == 0 {
		writeError(w, http.StatusBadRequest, "send a picture (up to 15 MB)")
		return nil, false
	}
	return data, true
}

// setAvatar saves (data != nil) or removes someone's picture.
func (s *Server) setAvatar(w http.ResponseWriter, id string, data []byte) {
	path, ok := s.avatarPath(id)
	if !ok {
		writeError(w, http.StatusNotFound, "no such person")
		return
	}
	version := ""
	if data != nil {
		pic, err := avatarJPEG(data)
		if err != nil {
			writeError(w, http.StatusBadRequest, capitalize(err.Error()))
			return
		}
		if err := os.MkdirAll(s.avatarDir(), 0o700); err != nil {
			writeError(w, http.StatusInternalServerError, "could not save")
			return
		}
		tmp := path + ".part"
		if err := os.WriteFile(tmp, pic, 0o600); err != nil || os.Rename(tmp, path) != nil {
			writeError(w, http.StatusInternalServerError, "could not save")
			return
		}
		version = strconv.FormatInt(time.Now().UnixMilli(), 36)
	}
	m, err := s.store.UpdateMember(id, MemberPatch{Photo: &version})
	if errors.Is(err, ErrNotFound) {
		writeError(w, http.StatusNotFound, "no such person")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not save")
		return
	}
	if data == nil {
		os.Remove(path)
	}
	writeJSON(w, http.StatusOK, toPublic([]Member{*m})[0])
}

// POST /api/me/photo: your picture. DELETE: back to your emoji or initial.
func (s *Server) handleMyPhoto(w http.ResponseWriter, r *http.Request, me *Member) {
	if me.access() == AccessYoungerChild {
		writeError(w, http.StatusForbidden, "a parent sets your picture")
		return
	}
	if r.Method == http.MethodDelete || r.URL.Path == "/api/me/photo/delete" {
		s.setAvatar(w, me.ID, nil)
		return
	}
	data, ok := readPicture(w, r)
	if !ok {
		return
	}
	s.setAvatar(w, me.ID, data)
}

// POST /api/admin/members/{id}/photo (DELETE to remove): someone's picture, by an admin.
func (s *Server) handleAdminMemberPhoto(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if r.Method == http.MethodDelete {
		s.setAvatar(w, id, nil)
		return
	}
	data, ok := readPicture(w, r)
	if !ok {
		return
	}
	s.setAvatar(w, id, data)
}

// GET /api/avatars/{id}: someone's picture, for anyone in the family.
func (s *Server) handleAvatar(w http.ResponseWriter, r *http.Request, me *Member) {
	path, ok := s.avatarPath(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	// The address carries the picture's version (?v=), so it can be kept a long time.
	w.Header().Set("Cache-Control", "private, max-age=2592000")
	w.Write(data)
}

// removeAvatar forgets someone's picture file (when they leave the family).
func (s *Server) removeAvatar(id string) {
	if path, ok := s.avatarPath(id); ok {
		os.Remove(path)
	}
}
