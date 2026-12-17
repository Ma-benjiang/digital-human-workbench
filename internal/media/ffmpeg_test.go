package media

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestNoDownloadWithoutConsent(t *testing.T) {
	calls := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++ }))
	defer s.Close()
	m := New(t.TempDir())
	m.ReleaseURL = s.URL
	if _, err := m.Download(context.Background(), false, func(string) {}); err == nil {
		t.Fatal("expected consent check")
	}
	if calls != 0 {
		t.Fatal("download happened without consent")
	}
}
func TestDetectDoesNotUseNetwork(t *testing.T) {
	calls := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++ }))
	defer s.Close()
	m := New(t.TempDir())
	m.ReleaseURL = s.URL
	m.Detect()
	if calls != 0 {
		t.Fatal("detection attempted network")
	}
}
func TestInvalidSelectionIsNotSaved(t *testing.T) {
	m := New(t.TempDir())
	if _, err := m.Select("/nonexistent/ffmpeg"); err == nil {
		t.Fatal("expected validation")
	}
	if m.Configured != "" {
		t.Fatal("invalid path was persisted")
	}
}

func TestPlatformDownloadNames(t *testing.T) {
	for _, tt := range [][3]string{{"darwin", "amd64", "ffmpeg-darwin-x64.gz"}, {"darwin", "arm64", "ffmpeg-darwin-arm64.gz"}, {"windows", "amd64", "ffmpeg-win32-x64.gz"}} {
		if got := assetName(tt[0], tt[1]); got != tt[2] {
			t.Fatalf("got %s", got)
		}
	}
}
func TestDownloadChecksumCancellationAndCache(t *testing.T) {
	for _, mode := range []string{"success", "checksum", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			var buf bytes.Buffer
			gz := gzip.NewWriter(&buf)
			_, _ = gz.Write([]byte("new-binary"))
			_ = gz.Close()
			sum := sha256.Sum256(buf.Bytes())
			digest := hex.EncodeToString(sum[:])
			if mode == "checksum" {
				digest = strings.Repeat("0", 64)
			}
			var server *httptest.Server
			calls := 0
			server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.URL.Path == "/release" {
					_ = json.NewEncoder(w).Encode(map[string]any{"assets": []map[string]string{{"name": assetName(runtime.GOOS, runtime.GOARCH), "browser_download_url": server.URL + "/binary", "digest": "sha256:" + digest}}})
					return
				}
				_, _ = w.Write(buf.Bytes())
			}))
			defer server.Close()
			m := New(t.TempDir())
			m.ReleaseURL = server.URL + "/release"
			m.Probe = func(path string) (string, error) {
				if strings.Contains(path, ".download-") {
					return "ffmpeg version test", nil
				}
				return "", errors.New("not available")
			}
			old := filepath.Join(m.CacheDir, executable())
			_ = os.WriteFile(old, []byte("old-binary"), 0700)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if mode == "cancel" {
				cancel()
			}
			_, err := m.Download(ctx, true, func(string) {})
			if mode == "success" {
				if err != nil {
					t.Fatal(err)
				}
				b, _ := os.ReadFile(old)
				if string(b) != "new-binary" {
					t.Fatal("binary not installed")
				}
			} else {
				if err == nil {
					t.Fatal("expected failure")
				}
				b, _ := os.ReadFile(old)
				if string(b) != "old-binary" {
					t.Fatal("existing cache was damaged")
				}
			}
			files, _ := filepath.Glob(filepath.Join(m.CacheDir, ".download-*"))
			if len(files) > 0 {
				t.Fatal("temporary download leaked")
			}
			if mode == "cancel" && calls != 0 {
				t.Fatal("cancelled download made network request")
			}
		})
	}
}
