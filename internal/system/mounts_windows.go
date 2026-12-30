//go:build windows

package system

import (
	"os"
	"path/filepath"
	"strings"
)

// onSystemDisk reports whether the folder path is on the drive that has Windows.
func onSystemDisk(path string) bool {
	return strings.EqualFold(filepath.VolumeName(path), os.Getenv("SystemDrive"))
}
