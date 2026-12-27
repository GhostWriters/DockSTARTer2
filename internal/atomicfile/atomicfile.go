// Package atomicfile writes files in one step.
package atomicfile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// Write writes data to path so that neither a crash, a full disk nor another process
// saving at the same time leaves it half written: it goes to a temporary file in the same
// folder, which then takes path's place. Of a symlink the target is written, even one that
// doesn't exist yet. The file keeps its mode, and on Linux and macOS its owner; a new one
// gets mode. A file that can't be read or written isn't replaced.
func Write(path string, data []byte, mode os.FileMode) error {
	target := linkTarget(path)
	existing, err := os.Stat(target)
	if err == nil {
		mode = existing.Mode().Perm()
		if mode&0200 == 0 {
			return &os.PathError{Op: "write", Path: target, Err: os.ErrPermission}
		}
		f, err := os.Open(target)
		if err != nil {
			return err
		}
		f.Close()
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	} else {
		existing = nil
	}

	dir := filepath.Dir(target)
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(target)+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // unless it's renamed

	// Mode and owner go through the open file, not its path, so nothing
	// swapped in at that path can be changed instead.
	err = writeAndSync(tmp, data, mode, existing)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), target); err != nil {
		return err
	}
	syncDir(dir)
	return nil
}

// writeAndSync writes data to f, gives it mode and existing's owner (nil
// for a new file), then flushes it to disk.
func writeAndSync(f *os.File, data []byte, mode os.FileMode, existing os.FileInfo) error {
	if _, err := f.Write(data); err != nil {
		return err
	}
	if err := f.Chmod(mode); err != nil {
		return err
	}
	if existing != nil {
		matchOwner(f, existing)
	}
	return f.Sync()
}

// linkTarget follows path through any chain of symlinks to the file it names,
// which may not exist yet. filepath.EvalSymlinks can't, since it fails on a
// link to a missing file. A loop gives up after 40 links, leaving the path
// as far as it got.
func linkTarget(path string) string {
	for range 40 {
		info, err := os.Lstat(path)
		if err != nil || info.Mode()&os.ModeSymlink == 0 {
			return path
		}
		link, err := os.Readlink(path)
		if err != nil {
			return path
		}
		if !filepath.IsAbs(link) {
			link = filepath.Join(filepath.Dir(path), link)
		}
		path = link
	}
	return path
}
