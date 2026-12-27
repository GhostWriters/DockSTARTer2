//go:build !windows

package update

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
)

// serveReleases answers for GitHub with the versions given, each a program that
// is its version's name.
func serveReleases(t *testing.T, repoSlug string, versions ...string) {
	t.Helper()
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	oldURL := githubURL
	t.Cleanup(func() {
		githubURL = oldURL
		server.Close()
	})
	githubURL = server.URL + "/"
	for _, version := range versions {
		mux.HandleFunc(strings.TrimPrefix(archiveURL(version, repoSlug), server.URL), func(w http.ResponseWriter, _ *http.Request) {
			compressed := gzip.NewWriter(w)
			archive := tar.NewWriter(compressed)
			_ = archive.WriteHeader(&tar.Header{Name: "README.md", Mode: 0644, Size: 4})
			_, _ = archive.Write([]byte("read"))
			_ = archive.WriteHeader(&tar.Header{Name: archiveBinaryName, Mode: 0755, Size: int64(len(version))})
			_, _ = archive.Write([]byte(version))
			_ = archive.Close()
			_ = compressed.Close()
		})
	}
	mux.HandleFunc("/broken/", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "broken", http.StatusInternalServerError)
	})
}

func TestIsPublished(t *testing.T) {
	serveReleases(t, defaultAppRepo, "v2.1")
	tests := []struct {
		tag, repo string
		want      bool
		failed    bool
	}{
		{tag: "v2.1", repo: defaultAppRepo, want: true},
		{tag: "v2.2", repo: defaultAppRepo},
		{tag: "v2.1", repo: "broken/repo", failed: true},
	}
	for _, tt := range tests {
		got, err := isPublished(t.Context(), tt.tag, tt.repo)
		if got != tt.want || (err != nil) != tt.failed {
			t.Errorf("isPublished(%s, %s) = %v, %v", tt.tag, tt.repo, got, err)
		}
	}

	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := isPublished(canceled, "v2.1", defaultAppRepo); !errors.Is(err, context.Canceled) {
		t.Errorf("isPublished without time left: %v", err)
	}
}

func TestInstallUpdate(t *testing.T) {
	serveReleases(t, defaultAppRepo, "v2.1")
	exe := filepath.Join(t.TempDir(), "renamed")
	if err := os.WriteFile(exe, []byte("old"), 0755); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		tag, want string
		failed    bool
	}{
		{"v2.2", "old", true},
		{"v2.1", "v2.1", false},
	} {
		if err := installUpdate(t.Context(), exe, archiveURL(tt.tag, defaultAppRepo)); (err != nil) != tt.failed {
			t.Errorf("%s: installUpdate: %v", tt.tag, err)
		}
		if got, _ := os.ReadFile(exe); string(got) != tt.want {
			t.Errorf("%s: the program is %q, want %q", tt.tag, got, tt.want)
		}
	}
	if left, _ := filepath.Glob(path.Join(filepath.Dir(exe), ".*")); len(left) > 0 {
		t.Errorf("left behind: %q", left)
	}
}
