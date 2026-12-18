package fetch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/artificial-polyglot/arti/request"
)

// TestDownloadFilesStopsAtFirstFailure checks that a failed file is reported, even when a later
// file would succeed, and that the files after it are not downloaded.
func TestDownloadFilesStopsAtFirstFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/missing.mp3" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte("abc"))
	}))
	defer server.Close()
	dir := t.TempDir()
	locations := []locationRec{
		{URL: server.URL + "/missing.mp3", Filename: "missing.mp3", FileSize: 3},
		{URL: server.URL + "/good.mp3", Filename: "good.mp3", FileSize: 3},
	}
	d := NewAPIDownloadClient(context.Background(), "ENGESV", request.Testament{NT: true})
	status := d.downloadFiles(dir, locations)
	if status == nil {
		t.Fatal("downloadFiles returned no error for a missing file")
	}
	if _, err := os.Stat(filepath.Join(dir, "good.mp3")); err == nil {
		t.Error("good.mp3 was downloaded after the failure")
	}
}
