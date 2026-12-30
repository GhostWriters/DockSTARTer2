//go:build !windows

package appenv

import (
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"

	"DockSTARTer2/internal/system"
)

func TestIsUnused(t *testing.T) {
	f := newTestFolders(t)
	uid, gid := system.GetIDs()
	if uid != os.Getuid() {
		t.Skip("the test's folders aren't of the account that DS2 runs for")
	}
	empty, full, link := filepath.Join(f.dir, "empty"), filepath.Join(f.dir, "full"), filepath.Join(f.dir, "link")
	f.write(filepath.Join(full, "folder", ".hidden"), "")
	nested := filepath.Join(f.dir, "nested")
	if err := os.MkdirAll(filepath.Join(nested, "a", "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(empty, link); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name string
		AppFolder
		want bool
	}{
		{"empty, for another user", AppFolder{Path: empty, UID: uid + 1, GID: gid}, true},
		{"empty, for another group", AppFolder{Path: empty, UID: uid, GID: gid + 1}, true},
		{"empty, with its owner", AppFolder{Path: empty, UID: uid, GID: gid}, false},
		{"with only folders in it", AppFolder{Path: nested, UID: uid + 1, GID: gid}, true},
		{"with a file in a folder in it", AppFolder{Path: full, UID: uid + 1, GID: gid}, false},
		{"a link to an empty one", AppFolder{Path: link, UID: uid + 1, GID: gid}, false},
		{"missing", AppFolder{Path: filepath.Join(f.dir, "none"), UID: uid + 1, GID: gid}, false},
	} {
		if test.IsUnused(f.conf) {
			t.Errorf("%s, but not only for apps: got true", test.name)
		}
		test.OnlyApps = true
		if got := test.IsUnused(f.conf); got != test.want {
			t.Errorf("%s: got %v", test.name, got)
		}
	}
}

// TestCreateFoldersOwner checks that each folder gets its own owner and permissions, and the
// ones it's in too, with the ones that need no privileges to set.
func TestCreateFoldersOwner(t *testing.T) {
	f := newTestFolders(t)
	uid := os.Getuid()
	groups, err := os.Getgroups()
	if err != nil || len(groups) == 0 || uid == 0 {
		t.Skip("no groups to give a folder to")
	}
	gid := groups[len(groups)-1]
	existing := filepath.Join(f.dir, "existing")
	if err := os.Mkdir(existing, 0o700); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(existing, "appdata")
	f.write(f.env(".env"), "DOCKER_VOLUME_CONFIG='"+config+"'\nPUID='"+strconv.Itoa(uid)+"'\nPGID='"+strconv.Itoa(os.Getgid())+"'\n")
	f.template("plex", "plex.folders", "${DOCKER_VOLUME_CONFIG?}/plex\n${DOCKER_VOLUME_CONFIG?}/plex/logs\n")
	f.template("plex", "plex.folders.toml", "[[folders]]\nuser = '${PUID?}:"+strconv.Itoa(gid)+"'\npaths = ['${DOCKER_VOLUME_CONFIG?}/plex']\n")
	folders, err := AppFolders(t.Context(), "PLEX", f.conf)
	if err != nil {
		t.Fatal(err)
	}
	// The deepest is the first to be created.
	folders = append([]AppFolder{{Path: filepath.Join(config, "plex", "logs", "old", "x"), UID: uid, GID: gid}}, folders...)
	if err := CreateFolders(t.Context(), folders, f.conf); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(existing); err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("the folder that was there has the permissions %v, %v", info.Mode(), err)
	}
	for path, want := range map[string]int{"": os.Getgid(), "plex": gid, "plex/logs": os.Getgid(), "plex/logs/old": os.Getgid(), "plex/logs/old/x": gid} {
		gotUID, gotGID, ok := system.FolderOwner(filepath.Join(config, path))
		if !ok || gotUID != uid || gotGID != want {
			t.Errorf("%s has the owner %d:%d (%v), want %d:%d", path, gotUID, gotGID, ok, uid, want)
		}
		info, err := os.Stat(filepath.Join(config, path))
		if err != nil || info.Mode().Perm() != 0o775 {
			t.Errorf("%s has the permissions %v, %v", path, info.Mode(), err)
		}
	}

	// A config file belongs to the owner of the folder in the .folders files that it's in.
	f.template("plex", filepath.Join("config", "plex", "plex.conf"), "a\n")
	f.template("plex", filepath.Join("config", "plex", "logs", "log.conf"), "b\n")
	files, err := StarterFiles("PLEX", folders, f.conf)
	if err != nil {
		t.Fatal(err)
	}
	CopyStarterFiles(t.Context(), files)
	for path, want := range map[string]int{"plex/plex.conf": gid, "plex/logs/log.conf": os.Getgid()} {
		info, err := os.Lstat(filepath.Join(config, path))
		if err != nil {
			t.Error(err)
			continue
		}
		owner := info.Sys().(*syscall.Stat_t)
		if int(owner.Uid) != uid || int(owner.Gid) != want || info.Mode().Perm() != 0o664 {
			t.Errorf("%s has the owner %d:%d and permissions %v, want %d:%d and 664", path, owner.Uid, owner.Gid, info.Mode(), uid, want)
		}
	}
}
