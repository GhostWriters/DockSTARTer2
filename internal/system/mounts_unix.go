//go:build !windows

package system

import (
	"os"
	"path/filepath"
	"syscall"
)

// onSystemDisk reports whether the folder path is on the system's disk, or on the one that
// has the folders that other disks are mounted in, rather than on a disk that is mounted.
func onSystemDisk(path string) bool {
	disk, ok := device(path)
	if !ok {
		return true
	}
	if root, ok := device("/"); ok && root == disk {
		return true
	}
	for _, folder := range mountFolders {
		real, err := filepath.EvalSymlinks(folder)
		if err != nil {
			continue
		}
		own, ok := device(real)
		in, _ := device(filepath.Dir(real))
		if ok && own == in && own == disk {
			return true
		}
	}
	return false
}

// device returns the number of the disk that path is on.
func device(path string) (uint64, bool) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false
	}
	return uint64(stat.Dev), true //nolint:unconvert // it's an int32 on macOS
}
