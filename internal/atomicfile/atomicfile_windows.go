//go:build windows

package atomicfile

import "os"

// matchOwner is a no-op on Windows, where a new file inherits the folder's
// permissions.
func matchOwner(*os.File, os.FileInfo) {}

// syncDir is a no-op on Windows, which doesn't support flushing a folder.
func syncDir(string) {}
