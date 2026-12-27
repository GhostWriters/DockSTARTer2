//go:build !windows

package system

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	dsexec "DockSTARTer2/internal/exec"
)

// fixPermissions gives root and what's in it the owner puid:pgid, and the permissions 0775
// for folders and 0664 for files, leaving symlinks and what's right already alone. A
// folder is fixed before it's read. It stops at the first error.
func fixPermissions(root string, puid, pgid int, doChown, doChmod, recursive bool) error {
	if !recursive {
		info, err := os.Lstat(root)
		if err != nil {
			return err
		}
		return fixEntry(root, info, puid, pgid, doChown, doChmod)
	}
	return filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		return fixEntry(p, info, puid, pgid, doChown, doChmod)
	})
}

// fixEntry corrects a single entry's ownership and/or mode, skipping
// whichever is already correct. Chown runs before chmod: if ownership was
// wrong, the subsequent chmod then operates on a file the target user owns.
func fixEntry(p string, info os.FileInfo, puid, pgid int, doChown, doChmod bool) error {
	if doChown && !ownerMatches(info, puid, pgid) {
		if err := os.Lchown(p, puid, pgid); err != nil {
			return err
		}
	}
	if doChmod && !modeMatches(info) {
		want := os.FileMode(0664)
		if info.IsDir() {
			want = 0775
		}
		if err := os.Chmod(p, want); err != nil {
			return err
		}
	}
	return nil
}

// FixOwnerMode gives path the owner uid:gid and the permissions mode, with sudo for what
// this process may not do. It's for the updated executable, whose owner and mode aren't
// those of the apps' files (applyPermissionFix).
func FixOwnerMode(ctx context.Context, path string, uid, gid int, mode os.FileMode) error {
	needChown := true
	needChmod := true
	if info, err := os.Lstat(path); err == nil {
		if st, ok := info.Sys().(*syscall.Stat_t); ok {
			needChown = int(st.Uid) != uid || int(st.Gid) != gid
		}
		needChmod = info.Mode().Perm() != mode.Perm()
	}

	nativeChown := !needChown || hasCapChown()
	// Native chmod needs either CAP_FOWNER, or the file to already be owned
	// by this process's own uid -- true after a native chown above only if
	// uid matches our own; after a sudo chown it generally isn't.
	nativeChmod := !needChmod || hasCapFowner() || (nativeChown && os.Getuid() == uid)

	if needChown {
		if nativeChown {
			if err := os.Lchown(path, uid, gid); err != nil {
				return fmt.Errorf("failed to chown: %w", err)
			}
		} else if err := dsexec.Sudo(ctx, "chown", fmt.Sprintf("%d:%d", uid, gid), path); err != nil {
			return fmt.Errorf("failed to chown: %w", err)
		}
	}
	if needChmod {
		if nativeChmod {
			if err := os.Chmod(path, mode); err != nil {
				return fmt.Errorf("failed to chmod: %w", err)
			}
		} else if err := dsexec.Sudo(ctx, "chmod", fmt.Sprintf("%o", mode.Perm()), path); err != nil {
			return fmt.Errorf("failed to chmod: %w", err)
		}
	}
	return nil
}
