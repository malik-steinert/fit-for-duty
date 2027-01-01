package app

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"image"
	"image/jpeg"
	"io"
	"log"
	"net/http"
)

const (
	maxAvatarBytes = 512 << 10 // what may arrive; the interface sends a tenth of it
	maxAvatarSide  = 512       // pixels; the interface cuts the picture to a square of 256
)

var errPicture = refusal{http.StatusBadRequest, "picture_invalid"}

// cleanAvatar re-encodes the picture. Only pixels survive, so place and device are not kept with it.
func cleanAvatar(body io.Reader) ([]byte, error) {
	raw, err := io.ReadAll(body)
	if err != nil { // more than the limit of the request
		return nil, errPicture
	}
	size, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || size.Width > maxAvatarSide || size.Height > maxAvatarSide {
		return nil, errPicture
	}
	picture, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, errPicture
	}
	var clean bytes.Buffer
	err = jpeg.Encode(&clean, picture, &jpeg.Options{Quality: 85})
	return clean.Bytes(), err
}

// Avatar returns the picture of a person and its version, which is empty if there is none. The version changes
// with the picture, so that a browser can keep it until then.
func (s *Store) Avatar(owner string) (picture []byte, version string, err error) {
	err = s.queryRow("SELECT picture, version FROM avatars WHERE owner = ?", owner).Scan(&picture, &version)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", nil
	}
	return picture, version, err
}

func (s *Store) avatarVersion(owner string) (version string, err error) {
	if err = s.queryRow("SELECT version FROM avatars WHERE owner = ?", owner).Scan(&version); errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return version, err
}

func (s *Store) SetAvatar(owner string, picture []byte) error {
	return s.inTx(func(tx *sql.Tx) error { return s.setAvatarIn(tx, owner, picture) })
}

func (s *Store) setAvatarIn(tx *sql.Tx, owner string, picture []byte) error {
	sum := sha256.Sum256(picture)
	if _, err := tx.Exec(s.sql("DELETE FROM avatars WHERE owner = ?"), owner); err != nil {
		return err
	}
	_, err := tx.Exec(s.sql("INSERT INTO avatars (owner, picture, version) VALUES (?, ?, ?)"), owner, picture, hex.EncodeToString(sum[:8]))
	return err
}

func (s *Store) DeleteAvatar(owner string) error {
	_, err := s.exec("DELETE FROM avatars WHERE owner = ?", owner)
	return err
}

func (a *App) putAvatar(owner string, r *http.Request) (int, any, error) {
	picture, err := cleanAvatar(r.Body)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusNoContent, nil, a.store.SetAvatar(owner, picture)
}

func (a *App) deleteAvatar(owner string, _ *http.Request) (int, any, error) {
	return http.StatusNoContent, nil, a.store.DeleteAvatar(owner)
}

// getAvatar answers with the picture itself. Nobody gets the picture of somebody else: there is no way to name one.
func (a *App) getAvatar(w http.ResponseWriter, r *http.Request) {
	owner, ok := a.signedIn(w, r)
	if !ok {
		return
	}
	picture, version, err := a.store.Avatar(owner)
	if err != nil {
		log.Printf("%s %s: %v", r.Method, r.Pattern, err)
		reply(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	if version == "" {
		reply(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	etag := `"` + version + `"`
	w.Header().Set("Cache-Control", "private, no-cache") // kept by the browser, but asked about every time
	w.Header().Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	if _, err := w.Write(picture); err != nil {
		log.Printf("write response: %v", err)
	}
}

// pictureForExport is the picture in the form a JSON file can carry and any browser can show.
func (s *Store) pictureForExport(owner string) (string, error) {
	picture, version, err := s.Avatar(owner)
	if err != nil || version == "" {
		return "", err
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(picture), nil
}
