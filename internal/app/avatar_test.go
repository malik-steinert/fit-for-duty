package app

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"strings"
	"testing"
)

// picture draws a square of the given size; the colour makes two pictures differ.
func picture(t *testing.T, size int, shade uint8, asPNG bool) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			img.Set(x, y, color.RGBA{shade, uint8(x), uint8(y), 255})
		}
	}
	var b bytes.Buffer
	var err error
	if asPNG {
		err = png.Encode(&b, img)
	} else {
		err = jpeg.Encode(&b, img, nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// send is for what is not JSON: it returns the answer as it came.
func (c client) send(method, path string, body []byte, headers ...string) (*http.Response, []byte) {
	c.t.Helper()
	request, err := http.NewRequest(method, c.base+path, bytes.NewReader(body))
	if err != nil {
		c.t.Fatal(err)
	}
	if c.user != "" {
		request.Header.Set("Remote-User", c.user)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		request.Header.Set(headers[i], headers[i+1])
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		c.t.Fatal(err)
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(response.Body)
	return response, raw
}

func TestAProfilePictureIsKeptForItsOwnerOnly(t *testing.T) {
	c := newClient(t)
	version := func() string {
		t.Helper()
		var session struct{ Avatar *string }
		c.do("GET", "/api/session", "", 200, &session)
		if session.Avatar == nil {
			t.Fatal("the session does not say whether there is a picture")
		}
		return *session.Avatar
	}
	if version() != "" {
		t.Fatal("a picture before one was set")
	}
	if got, _ := c.send("GET", "/api/avatar", nil); got.StatusCode != 404 {
		t.Fatalf("no picture: %d", got.StatusCode)
	}

	// A comment stands for everything a camera writes into a file beside the pixels.
	photo := picture(t, 256, 10, false)
	photo = append(append(append([]byte{}, photo[:2]...), 0xFF, 0xFE, 0x00, 0x0E), append([]byte("secret-place"), photo[2:]...)...)
	if got, body := c.send("PUT", "/api/avatar", photo, "Content-Type", "image/jpeg"); got.StatusCode != 204 {
		t.Fatalf("saving: %d %s", got.StatusCode, body)
	}
	first := version()
	if first == "" {
		t.Fatal("the session does not know the picture")
	}
	got, stored := c.send("GET", "/api/avatar", nil)
	if got.StatusCode != 200 || got.Header.Get("Content-Type") != "image/jpeg" || got.Header.Get("ETag") != `"`+first+`"` || !strings.Contains(got.Header.Get("Cache-Control"), "private") {
		t.Fatalf("reading: %d %v", got.StatusCode, got.Header)
	}
	if size, format, err := image.DecodeConfig(bytes.NewReader(stored)); err != nil || format != "jpeg" || size.Width != 256 || size.Height != 256 {
		t.Fatalf("stored picture: %v %s %+v", err, format, size)
	}
	if bytes.Contains(stored, []byte("secret-place")) {
		t.Fatal("more than the pixels was kept")
	}
	if got, body := c.send("GET", "/api/avatar", nil, "If-None-Match", `"`+first+`"`); got.StatusCode != 304 || len(body) != 0 {
		t.Fatalf("unchanged: %d, %d bytes", got.StatusCode, len(body))
	}

	// A PNG is fine too, and another picture has another version, so that no device keeps showing the old one.
	if got, body := c.send("PUT", "/api/avatar", picture(t, 512, 200, true), "Content-Type", "image/png"); got.StatusCode != 204 {
		t.Fatalf("replacing: %d %s", got.StatusCode, body)
	}
	second := version()
	if second == "" || second == first {
		t.Fatalf("version after replacing: %q, before %q", second, first)
	}
	if got, _ := c.send("GET", "/api/avatar", nil, "If-None-Match", `"`+first+`"`); got.StatusCode != 200 {
		t.Fatalf("the old version still counts as current: %d", got.StatusCode)
	}

	// What is refused leaves the picture as it was.
	for name, bad := range map[string][]byte{"too large": picture(t, 513, 1, true), "no picture": []byte("<svg onload=alert(1)>"), "empty": nil,
		"too many bytes": append(picture(t, 16, 1, true), make([]byte, maxAvatarBytes)...)} {
		got, body := c.send("PUT", "/api/avatar", bad, "Content-Type", "image/png")
		if got.StatusCode != 400 || !strings.Contains(string(body), `"picture_invalid"`) {
			t.Fatalf("%s: %d %s", name, got.StatusCode, body)
		}
	}
	if version() != second {
		t.Fatal("a refused picture changed the stored one")
	}

	var export struct{ Picture string }
	c.do("GET", "/api/export", "", 200, &export)
	data, found := strings.CutPrefix(export.Picture, "data:image/jpeg;base64,")
	if raw, err := base64.StdEncoding.DecodeString(data); !found || err != nil || len(raw) == 0 {
		t.Fatalf("export: %.60s", export.Picture)
	}

	c.user = "jordan"
	if got, _ := c.send("GET", "/api/avatar", nil); got.StatusCode != 404 || version() != "" {
		t.Fatalf("jordan sees the picture of morgan: %d", got.StatusCode)
	}
	c.do("GET", "/api/export", "", 200, &export)
	if got, _ := c.send("DELETE", "/api/avatar", nil); got.StatusCode != 204 { // nothing there, nothing wrong
		t.Fatalf("jordan removing nothing: %d", got.StatusCode)
	}
	c.user = "morgan"
	if version() != second {
		t.Fatal("jordan removed the picture of morgan")
	}
	if got, _ := c.send("DELETE", "/api/avatar", nil); got.StatusCode != 204 {
		t.Fatalf("removing: %d", got.StatusCode)
	}
	if got, _ := c.send("GET", "/api/avatar", nil); got.StatusCode != 404 || version() != "" {
		t.Fatalf("after removing: %d %q", got.StatusCode, version())
	}
	c.user = ""
	if got, _ := c.send("GET", "/api/avatar", nil); got.StatusCode != 401 {
		t.Fatalf("without a name: %d", got.StatusCode)
	}
}

func TestAProfilePictureFollowsItsAccount(t *testing.T) {
	store := openTestStore(t)
	clean, err := cleanAvatar(bytes.NewReader(picture(t, 64, 5, true)))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetAvatar("morgan", clean); err != nil {
		t.Fatal(err)
	}
	if err := store.RenameUser("jordan", "morgan"); err == nil {
		t.Fatal("a name with a picture was given to somebody else")
	}
	if err := store.RenameUser("morgan", "data"); err != nil {
		t.Fatal(err)
	}
	if got, version, err := store.Avatar("data"); err != nil || version == "" || !bytes.Equal(got, clean) {
		t.Fatalf("after renaming: %v %q, %d bytes", err, version, len(got))
	}
	if _, version, _ := store.Avatar("morgan"); version != "" {
		t.Fatal("the old name kept the picture")
	}
	if err := store.DeleteUser("data"); err != nil {
		t.Fatal(err)
	}
	if got, version, err := store.Avatar("data"); err != nil || version != "" || got != nil {
		t.Fatalf("a deleted account left its picture: %v %q", err, version)
	}
}
