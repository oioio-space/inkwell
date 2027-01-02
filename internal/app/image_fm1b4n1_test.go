package app_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/oioio-space/inkwell/internal/app"
)

// FM1b-4n1 (docs/design/spec.md §5.7, GF-4): the webview tells the person that the open file left the disk, and closes
// it to her keys, on this answer. 404 is said of a file that does not exist, and of nothing else: an error is 503,
// which is no answer, so no look.
func TestFM1B4N1HeadSaysGoneOnlyOfAMissingFile(t *testing.T) {
	must := func(t *testing.T, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name, rel string
		// change does to the project folder dir what happened outside Inkwell.
		change func(t *testing.T, dir string)
		want   int
	}{
		{"Removed", "notes.txt", func(t *testing.T, dir string) {
			must(t, os.Remove(filepath.Join(dir, "notes.txt")))
		}, http.StatusNotFound},
		{"Renamed", "notes.txt", func(t *testing.T, dir string) {
			must(t, os.Rename(filepath.Join(dir, "notes.txt"), filepath.Join(dir, "letter.txt")))
		}, http.StatusNotFound},
		{"FolderRemoved", "sub/notes.txt", func(*testing.T, string) {}, http.StatusNotFound},
		{"PermissionRefused", "sub/notes.txt", func(t *testing.T, dir string) {
			if runtime.GOOS == "windows" || os.Getuid() == 0 {
				t.Skip("no folder refuses this user")
			}
			sub := filepath.Join(dir, "sub")
			must(t, os.Mkdir(sub, 0o700))
			must(t, os.WriteFile(filepath.Join(sub, "notes.txt"), []byte("hello"), 0o600))
			must(t, os.Chmod(sub, 0o000))
			t.Cleanup(func() { _ = os.Chmod(sub, 0o700) }) //nolint:gosec // so that the test folder can be removed
		}, http.StatusServiceUnavailable},
		{"SecondName", "notes.txt", func(t *testing.T, dir string) {
			must(t, os.Link(filepath.Join(dir, "notes.txt"), filepath.Join(dir, "same.txt")))
		}, http.StatusServiceUnavailable},
		{"NotAFile", "notes.txt", func(t *testing.T, dir string) {
			must(t, os.Remove(filepath.Join(dir, "notes.txt")))
			must(t, os.Mkdir(filepath.Join(dir, "notes.txt"), 0o700))
		}, http.StatusNotFound},
		{"Link", "notes.txt", func(t *testing.T, dir string) {
			must(t, os.Remove(filepath.Join(dir, "notes.txt")))
			must(t, os.Symlink(filepath.Join(dir, "main.typ"), filepath.Join(dir, "notes.txt")))
		}, http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, token, dir := imageServerIn(t)
			tc.change(t, dir)
			for _, route := range []string{"/project-text", "/project-image"} {
				target := route + "?path=" + url.QueryEscape(tc.rel)
				req := httptest.NewRequestWithContext(t.Context(), http.MethodHead, target, nil)
				req.Header.Set(app.TokenHeader, token)
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, req)
				if rec.Code != tc.want || rec.Header().Get("ETag") != "" {
					t.Errorf("HEAD %s = %d, ETag %q; want %d and no ETag", target, rec.Code, rec.Header().Get("ETag"), tc.want)
				}
			}
		})
	}
}
