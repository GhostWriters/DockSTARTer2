package system

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"DockSTARTer2/internal/console"
	dsexec "DockSTARTer2/internal/exec"
	"DockSTARTer2/internal/logger"
)

// MoveFolder moves src to dst: it first fixes src's ownership and
// permissions if needed (in-process with the setcap grant, so no sudo), then
// tries a rename, then mv (which also crosses filesystems), then sudo mv on a
// permission error.
func MoveFolder(ctx context.Context, src, dst string) error {
	fixOwnership(ctx, src)
	return moveFolder(ctx, src, dst)
}

// fixOwnership runs TrySetPermissions on path, warning on failure; the move
// or removal that follows reports its own error if it still can't proceed.
func fixOwnership(ctx context.Context, path string) {
	if err := TrySetPermissions(ctx, path); err != nil {
		logger.Warn(ctx, "Failed to set ownership/permissions of '"+console.FormatFolderPath(path)+"': %v", err)
	}
}

func moveFolder(ctx context.Context, src, dst string) error {
	logger.Info(ctx, "Running: {{|RunningCommand|}}mv \"%s\" \"%s\"{{[-]}}", src, dst)
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	if _, err := os.Lstat(src); err != nil {
		return err
	}
	mv := exec.CommandContext(ctx, "mv", src, dst)
	mv.Env = append(os.Environ(), "LC_ALL=C") // untranslated, for the check below
	out, err := mv.CombinedOutput()
	if err == nil {
		return nil
	}
	if !strings.Contains(strings.ToLower(string(out)), "permission denied") {
		return commandError(out, err)
	}
	return runSudo(ctx, "mv", src, dst)
}

// RemoveFolder removes path and everything in it, falling back to sudo rm
// on a permission error.
func RemoveFolder(ctx context.Context, path string) error {
	logger.Info(ctx, "Running: {{|RunningCommand|}}rm -rf \"%s\"{{[-]}}", path)
	err := os.RemoveAll(path)
	if err == nil || !errors.Is(err, fs.ErrPermission) {
		return err
	}
	return runSudo(ctx, "rm", "-rf", path)
}

func runSudo(ctx context.Context, name string, args ...string) error {
	cmd, err := dsexec.SudoCommand(ctx, name, args...)
	if err != nil {
		return err
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		return commandError(out, err)
	}
	return nil
}

func commandError(out []byte, err error) error {
	if msg := strings.TrimSpace(string(out)); msg != "" {
		return fmt.Errorf("%s: %w", msg, err)
	}
	return err
}

// MergeResult reports what MergeFolder did with src's top-level entries.
type MergeResult struct {
	Moved     []string // only in src; moved into dst
	Removed   []string // identical copy already in dst; removed from src
	Conflicts []string // different copy in dst; both left in place
	Failed    []string // move or removal failed (already warned)
}

// MergeFolder merges src's top-level entries into dst without overwriting
// anything: an entry only in src is moved, one identical to dst's copy is
// removed from src, and one that differs is left in both places and listed
// in Conflicts. Entries named in skip are neither moved nor compared. When
// only skip entries remain, src is removed. src's ownership and permissions
// are fixed first, as in MoveFolder.
func MergeFolder(ctx context.Context, src, dst string, skip ...string) (MergeResult, error) {
	var res MergeResult
	entries, err := os.ReadDir(src)
	if err != nil {
		return res, err
	}
	if err := os.MkdirAll(dst, 0700); err != nil {
		return res, err
	}
	fixOwnership(ctx, src)
	remaining := 0
	for _, e := range entries {
		name := e.Name()
		if slices.Contains(skip, name) {
			continue
		}
		from, to := filepath.Join(src, name), filepath.Join(dst, name)
		if _, err := os.Lstat(to); os.IsNotExist(err) {
			if err := moveFolder(ctx, from, to); err != nil {
				logger.Warn(ctx, "Failed to move '"+console.FormatFolderPath(from)+"' to '"+console.FormatFolderPath(to)+"': %v", err)
				res.Failed = append(res.Failed, name)
				remaining++
				continue
			}
			res.Moved = append(res.Moved, name)
			continue
		}
		if !sameTree(from, to) {
			res.Conflicts = append(res.Conflicts, name)
			remaining++
			continue
		}
		if err := RemoveFolder(ctx, from); err != nil {
			logger.Warn(ctx, "Failed to remove '"+console.FormatFolderPath(from)+"': %v", err)
			res.Failed = append(res.Failed, name)
			remaining++
			continue
		}
		res.Removed = append(res.Removed, name)
	}
	if remaining == 0 {
		if err := RemoveFolder(ctx, src); err != nil {
			logger.Warn(ctx, "Failed to remove '"+console.FormatFolderPath(src)+"': %v", err)
		}
	}
	return res, nil
}

// sameTree reports whether a and b hold the same files and folders with the
// same contents, ignoring permissions and timestamps.
func sameTree(a, b string) bool {
	ai, aerr := os.Lstat(a)
	bi, berr := os.Lstat(b)
	if aerr != nil || berr != nil || ai.Mode().Type() != bi.Mode().Type() {
		return false
	}
	switch {
	case ai.Mode().Type() == fs.ModeSymlink:
		at, aerr := os.Readlink(a)
		bt, berr := os.Readlink(b)
		return aerr == nil && berr == nil && at == bt
	case ai.IsDir():
		ae, aerr := os.ReadDir(a)
		be, berr := os.ReadDir(b)
		if aerr != nil || berr != nil || len(ae) != len(be) {
			return false
		}
		for i := range ae {
			if ae[i].Name() != be[i].Name() || !sameTree(filepath.Join(a, ae[i].Name()), filepath.Join(b, be[i].Name())) {
				return false
			}
		}
		return true
	default:
		if ai.Size() != bi.Size() {
			return false
		}
		ad, aerr := os.ReadFile(a)
		bd, berr := os.ReadFile(b)
		return aerr == nil && berr == nil && bytes.Equal(ad, bd)
	}
}
