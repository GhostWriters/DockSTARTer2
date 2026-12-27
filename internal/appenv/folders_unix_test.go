//go:build !windows

package appenv

import (
	"os"
	"path/filepath"
	"strconv"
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
	f.write(filepath.Join(full, ".hidden"), "")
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
		{"with a file in it", AppFolder{Path: full, UID: uid + 1, GID: gid}, false},
		{"a link to an empty one", AppFolder{Path: link, UID: uid + 1, GID: gid}, false},
		{"missing", AppFolder{Path: filepath.Join(f.dir, "none"), UID: uid + 1, GID: gid}, false},
	} {
		if got := test.isUnused(f.conf); got != test.want {
			t.Errorf("%s: got %v", test.name, got)
		}
	}
}

// TestCreateAppFoldersOwner checks that each folder gets its own owner and permissions, with
// the ones that need no privileges to set.
func TestCreateAppFoldersOwner(t *testing.T) {
	f := newTestFolders(t)
	uid := os.Getuid()
	groups, err := os.Getgroups()
	if err != nil || len(groups) == 0 || uid == 0 {
		t.Skip("no groups to give a folder to")
	}
	gid := groups[len(groups)-1]
	config := filepath.Join(f.dir, "appdata")
	f.write(f.env(".env"), "DOCKER_VOLUME_CONFIG='"+config+"'\nPUID='"+strconv.Itoa(uid)+"'\nPGID='"+strconv.Itoa(os.Getgid())+"'\n")
	f.template("plex", "plex.folders", "${DOCKER_VOLUME_CONFIG?}/plex\n${DOCKER_VOLUME_CONFIG?}/plex/logs\n")
	f.template("plex", "plex.folders.toml", "[[folders]]\nuser = '${PUID?}:"+strconv.Itoa(gid)+"'\npaths = ['${DOCKER_VOLUME_CONFIG?}/plex']\n")
	if err := CreateAppFolders(t.Context(), "PLEX", f.conf); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]int{"plex": gid, "plex/logs": os.Getgid()} {
		gotUID, gotGID, ok := system.FolderOwner(filepath.Join(config, path))
		if !ok || gotUID != uid || gotGID != want {
			t.Errorf("%s has the owner %d:%d (%v), want %d:%d", path, gotUID, gotGID, ok, uid, want)
		}
		info, err := os.Stat(filepath.Join(config, path))
		if err != nil || info.Mode().Perm() != 0o775 {
			t.Errorf("%s has the permissions %v, %v", path, info.Mode(), err)
		}
	}
}
