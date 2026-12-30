package system

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"

	"DockSTARTer2/internal/console"
	dsexec "DockSTARTer2/internal/exec"
	"DockSTARTer2/internal/logger"
)

// applyPermissionFix sets the owner and permissions of path (fixPermissions), in this
// process if it may, else in a DS2 run by sudo (RunInternalFixPermissions).
//
// It may change the permissions of its account's own files, and their group to another that
// the account is in. The rest takes CAP_CHOWN and CAP_FOWNER (see AutoSetcapStartup).
func applyPermissionFix(ctx context.Context, path string, puid, pgid int, doChown, doChmod, recursive bool) error {
	err := fixPermissions(path, puid, pgid, doChown, doChmod, recursive)
	if !errors.Is(err, fs.ErrPermission) {
		return err
	}

	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("cannot locate own executable for elevated re-exec: %w", err)
	}
	logger.Debug(ctx, "Re-executing via sudo to fix ownership/permissions.")
	return dsexec.Sudo(ctx, exe,
		InternalFixPermissionsArg,
		strconv.Itoa(puid), strconv.Itoa(pgid),
		bit(doChown), bit(doChmod), bit(recursive),
		path)
}

func bit(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

// SetPermissions mimics the bash set_permissions.sh logic exactly, exiting
// when the fix fails.
func SetPermissions(ctx context.Context, path string) {
	if err := TrySetPermissions(ctx, path); err != nil {
		logger.FatalWithStack(ctx, []string{
			"Failed to set ownership/permissions of folder '%s'.",
			"Error: %v",
		}, console.FormatFolderPath(path), err)
	}
}

// TrySetPermissions is SetPermissions returning the fix's error instead of
// exiting.
func TrySetPermissions(ctx context.Context, path string) error {
	puid, pgid := GetIDs()
	if puid == 0 || pgid == 0 {
		return nil
	}
	return setPermissions(ctx, path, puid, pgid, true)
}

// SetFolderOwner gives the folder path the owner uid:gid, and the permissions that
// SetPermissions does, but leaves what's in it alone.
func SetFolderOwner(ctx context.Context, path string, uid, gid int) error {
	return setPermissions(ctx, path, uid, gid, false)
}

// setPermissions gives path, and what's in it if recursive is set, the owner puid:pgid and
// the permissions of fixPermissions.
func setPermissions(ctx context.Context, path string, puid, pgid int, recursive bool) error {
	if runtime.GOOS == "windows" {
		return nil
	}

	if path == "" {
		return nil
	}

	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil
	}

	// 1. System path check
	if isSystemPath(path) {
		logger.Error(ctx, "Skipping permissions on '"+console.FormatFolderPath(path)+"' because it is a system path.")
		return nil
	}

	// 2. Check current ownership/permissions first. This is a read-only walk
	// needing no elevated privileges, so it's always safe regardless of
	// location -- only the chown/chmod below is a destructive action worth
	// warning about, so that warning is deferred until we know it'll run.
	logger.Info(ctx, "Checking ownership and permissions of '"+console.FormatFolderPath(path)+"'")

	needsChown, needsChmod := checkPermissions(path, puid, pgid, recursive)
	if !needsChown && !needsChmod {
		return nil
	}

	// 3. Take Ownership and/or Set Permissions -- only whichever is needed.
	home, _ := os.UserHomeDir()
	if !IsInside(path, home) {
		logger.Warn(ctx, "Setting permissions for '"+console.FormatFolderPath(path)+"' outside of '"+console.FormatFolderPath(home)+"' may be unsafe.")
	} else {
		logger.Info(ctx, "Setting permissions for '"+console.FormatFolderPath(path)+"'")
	}

	if needsChown {
		logger.Info(ctx, "Taking ownership of '%s' for user '{{|User|}}%d{{[-]}}' and group '{{|User|}}%d{{[-]}}'", console.FormatFolderPath(path), puid, pgid)
	}
	if needsChmod {
		logger.Info(ctx, "Setting file and folder permissions in '"+console.FormatFolderPath(path)+"'")
	}

	return applyPermissionFix(ctx, path, puid, pgid, needsChown, needsChmod, recursive)
}

// TakeOwnership mimics the non-recursive chown used in some bash scripts,
// and also corrects path's own permission bits (non-recursively) if they
// don't match DS2's target mode -- each checked (and skipped independently
// when already correct) via checkPermissions, same as SetPermissions.
func TakeOwnership(ctx context.Context, path string) {
	if runtime.GOOS == "windows" {
		return
	}

	if path == "" {
		return
	}

	if _, err := os.Stat(path); os.IsNotExist(err) {
		return
	}

	logger.Info(ctx, "Checking ownership and permissions of '"+console.FormatFolderPath(path)+"' (non-recursive).")

	puid, pgid := GetIDs()
	if puid == 0 || pgid == 0 {
		return
	}
	needsChown, needsChmod := checkPermissions(path, puid, pgid, false)
	if !needsChown && !needsChmod {
		return
	}

	if needsChown {
		logger.Info(ctx, "Taking ownership of '"+console.FormatFolderPath(path)+"' (non-recursive).")
	}
	if needsChmod {
		logger.Info(ctx, "Setting permissions of '"+console.FormatFolderPath(path)+"' (non-recursive).")
	}

	if err := applyPermissionFix(ctx, path, puid, pgid, needsChown, needsChmod, false); err != nil {
		logger.FatalWithStack(ctx, []string{
			"Failed to set ownership/permissions of folder '%s'.",
			"Error: %v",
		}, console.FormatFolderPath(path), err)
	}
}

// HardenOwnPath chmods a single file or directory DS2 itself owns (config,
// state, logs, host key) to mode, unconditionally, every startup, so it
// stays correct regardless of what created or last touched it. Unlike
// SetPermissions/TakeOwnership, this never touches ownership -- these paths
// are always owned by whoever is running DS2, never a docker app's
// puid:pgid -- and isn't about matching bash's set_permissions.sh convention.
func HardenOwnPath(ctx context.Context, path string, mode os.FileMode) {
	if runtime.GOOS == "windows" {
		return
	}
	if path == "" {
		return
	}
	info, err := os.Stat(path)
	if err != nil {
		return
	}
	if info.Mode().Perm() == mode.Perm() {
		return
	}
	if err := os.Chmod(path, mode); err != nil {
		logger.Warn(ctx, "Could not restrict permissions of '%s': %v", console.FormatFolderPath(path), err)
	}
}

// GetIDs returns the PUID and PGID detected from environment variables (SUDO_UID/SUDO_GID) or os package.
// Mirrors Bash: DETECTED_PUID=${SUDO_UID:-$UID} and DETECTED_PGID=$(id -g "${DETECTED_PUID}")
func GetIDs() (int, int) {
	if runtime.GOOS == "windows" {
		return 1000, 1000
	}

	uid := os.Getuid()
	if sudoUID := os.Getenv("SUDO_UID"); sudoUID != "" {
		if i, err := strconv.Atoi(sudoUID); err == nil {
			uid = i
		}
	}

	gid := os.Getgid()
	// Try to get group ID of the detected UID (which might be the sudo user)
	if u, err := user.LookupId(strconv.Itoa(uid)); err == nil {
		if i, err := strconv.Atoi(u.Gid); err == nil {
			gid = i
		}
	}

	// Double check SUDO_GID if id command failed or for extra parity
	if sudoGID := os.Getenv("SUDO_GID"); sudoGID != "" {
		if i, err := strconv.Atoi(sudoGID); err == nil {
			gid = i
		}
	}

	return uid, gid
}

// IsInside reports whether path is folder or somewhere in it.
func IsInside(path, folder string) bool {
	rel, err := filepath.Rel(folder, path)
	return err == nil && filepath.IsLocal(rel)
}

// IsSystemFolder reports whether path is one of the system's own folders, or in one.
func IsSystemFolder(path string) bool {
	systemFolders := []string{
		"/bin", "/boot", "/dev", "/etc", "/lib", "/lib32", "/lib64", "/libx32", "/proc", "/root",
		"/run", "/sbin", "/sys", "/usr", "/var/lib/docker", "/var/log", "/var/run",
		"/Library", "/System",
	}
	return path == "/" || !IsInside(path, "/run/media") &&
		slices.ContainsFunc(systemFolders, func(folder string) bool { return IsInside(path, folder) })
}

func isSystemPath(path string) bool {
	systemPaths := []string{
		"/", "/bin", "/boot", "/dev", "/etc", "/home", "/lib", "/media",
		"/mnt", "/opt", "/proc", "/root", "/sbin", "/srv", "/sys", "/tmp", "/unix",
		"/usr", "/usr/include", "/usr/lib", "/usr/libexec", "/usr/local", "/usr/share",
		"/var", "/var/log", "/var/mail", "/var/spool", "/var/tmp",
	}
	return slices.Contains(systemPaths, filepath.Clean(path))
}
