//go:build !windows

package system

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFindMissingFolder(t *testing.T) {
	prev := plainFolders
	plainFolders = nil // the test's folders may be in one
	t.Cleanup(func() { plainFolders = prev })
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home, other := filepath.Join(base, "home"), filepath.Join(base, "other")
	used := filepath.Join(base, "used")
	for _, dir := range []string{filepath.Join(home, "storage"), other, filepath.Join(used, "plex")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", home)
	link := func(target, name string) {
		t.Helper()
		if err := os.Symlink(target, name); err != nil {
			t.Fatal(err)
		}
	}
	link(other, filepath.Join(home, "disk"))
	link(filepath.Join(other, "gone"), filepath.Join(home, "gone"))
	link("../other/gone/too", filepath.Join(home, "relative"))
	link("loop", filepath.Join(home, "loop"))
	outside := onSystemDisk(other)

	for _, test := range []struct {
		name, path, created, first string
		unsure                     bool
	}{
		{"there", filepath.Join(home, "storage"), "", "", false},
		{"a link to one that's there", filepath.Join(home, "disk"), "", "", false},
		{"in the home folder", filepath.Join(home, "a", "b"), filepath.Join(home, "a", "b"), filepath.Join(home, "a"), false},
		{"right in the home folder", filepath.Join(home, "a"), filepath.Join(home, "a"), filepath.Join(home, "a"), false},
		{"in an empty folder", filepath.Join(other, "a", "b", "c"), filepath.Join(other, "a", "b", "c"), filepath.Join(other, "a"), outside},
		{"in one that has something", filepath.Join(used, "sonarr", "logs"), filepath.Join(used, "sonarr", "logs"), filepath.Join(used, "sonarr"), false},
		{"in a link to elsewhere", filepath.Join(home, "disk", "a"), filepath.Join(other, "a"), filepath.Join(other, "a"), outside},
		{"a link to nowhere", filepath.Join(home, "gone"), filepath.Join(other, "gone"), filepath.Join(other, "gone"), outside},
		{"in a link to nowhere", filepath.Join(home, "gone", "a"), filepath.Join(other, "gone", "a"), filepath.Join(other, "gone"), outside},
		{"in a relative link to nowhere", filepath.Join(home, "relative", "a"), filepath.Join(other, "gone", "too", "a"), filepath.Join(other, "gone"), outside},
		{"a link to itself", filepath.Join(home, "loop"), "", "", false},
	} {
		want := MissingFolder{Path: test.created, First: test.first, Unsure: test.unsure}
		if got, ok := FindMissingFolder(test.path); got != want || ok != (test.created != "") {
			t.Errorf("%s: got %+v, %v; want %+v", test.name, got, ok, want)
		}
	}
}

func TestMissingFolderFolders(t *testing.T) {
	for _, test := range []struct {
		missing MissingFolder
		want    string
	}{
		{MissingFolder{Path: "/a/b/c", First: "/a"}, "/a /a/b /a/b/c"},
		{MissingFolder{Path: "/a/b", First: "/a/b"}, "/a/b"},
	} {
		if got := strings.Join(test.missing.Folders(), " "); got != test.want {
			t.Errorf("%+v: got %q, want %q", test.missing, got, test.want)
		}
	}
}

func TestMayLackDisk(t *testing.T) {
	for folder, want := range map[string]bool{"/": true, "/opt": false, "/tmp": false, "/var": false} {
		if _, err := os.Stat(folder); err != nil || !onSystemDisk(folder) {
			continue
		}
		if got := mayLackDisk(folder); got != want {
			t.Errorf("%s: got %v", folder, got)
		}
	}
}

func TestIsSystemFolder(t *testing.T) {
	for path, want := range map[string]bool{
		"/": true, "/etc": true, "/etc/lsb-release": true, "/lib/modules": true, "/root/.ssh": true,
		"/var/run/docker.sock": true, "/run/media": false, "/run/media/me/disk": false,
		"/etcetera": false, "/home/me": false, "/mnt/nas": false, "/opt/appdata": false, "/var/data": false,
	} {
		if got := IsSystemFolder(path); got != want {
			t.Errorf("%s: got %v", path, got)
		}
	}
}

func TestOnSystemDisk(t *testing.T) {
	if !onSystemDisk("/") {
		t.Error("/ isn't on the system's disk")
	}
	if !onSystemDisk("/none/of/this") {
		t.Error("a folder that can't be read isn't taken for one on the system's disk")
	}
	if _, err := os.Stat("/proc/self"); err == nil && onSystemDisk("/proc") {
		t.Error("/proc, which is mounted, is on the system's disk")
	}
}
