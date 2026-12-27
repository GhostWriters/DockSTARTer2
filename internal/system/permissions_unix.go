//go:build !windows

package system

import (
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

// checkPermissions reports whether path's owner and permissions differ from those that
// fixPermissions sets, in all of the tree if recursive is set. It needs no privileges.
func checkPermissions(root string, puid, pgid int, recursive bool) (needsChown, needsChmod bool) {
	if !recursive {
		info, err := os.Lstat(root)
		if err != nil {
			return true, true
		}
		return !ownerMatches(info, puid, pgid), !modeMatches(info)
	}

	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			// Can't verify this entry (e.g. permission denied) -- assume a
			// fix is needed rather than silently skipping it.
			needsChown, needsChmod = true, true
			return filepath.SkipAll
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			needsChown, needsChmod = true, true
			return filepath.SkipAll
		}
		if !needsChown && !ownerMatches(info, puid, pgid) {
			needsChown = true
		}
		if !needsChmod && !modeMatches(info) {
			needsChmod = true
		}
		if needsChown && needsChmod {
			return filepath.SkipAll
		}
		return nil
	})
	return needsChown, needsChmod
}

// ownerMatches reports whether info is already owned by puid:pgid.
func ownerMatches(info os.FileInfo, puid, pgid int) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return false
	}
	return int(stat.Uid) == puid && int(stat.Gid) == pgid
}

// modeMatches reports whether info's mode already matches DS2's target for
// its type: 0775 for directories, 0664 for regular files.
func modeMatches(info os.FileInfo) bool {
	want := os.FileMode(0664)
	if info.IsDir() {
		want = 0775
	}
	return info.Mode().Perm() == want
}
