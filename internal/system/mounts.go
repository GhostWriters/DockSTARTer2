package system

import (
	"os"
	"path/filepath"
	"slices"
)

// mountFolders are the folders that other disks are usually mounted in, and plainFolders
// those that they aren't.
var (
	mountFolders = []string{"/mnt", "/media", "/run/media", "/Volumes"}
	plainFolders = []string{"/opt", "/tmp", "/var"}
)

// MissingFolder is a folder that doesn't exist yet.
type MissingFolder struct {
	Path   string // what it would be created as, with its links followed
	First  string // the outermost folder that would be created for it, or Path
	Unsure bool   // the disk that it's meant to be on may not be mounted
}

// Folders returns the folders that would be created for m: those from First to Path.
func (m MissingFolder) Folders() []string {
	folders := []string{m.Path}
	for folder := m.Path; folder != m.First; {
		folder = filepath.Dir(folder)
		folders = append(folders, folder)
	}
	slices.Reverse(folders)
	return folders
}

// FindMissingFolder returns what creating the folder path takes, and false if it's there.
func FindMissingFolder(path string) (MissingFolder, bool) {
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		return MissingFolder{}, false
	}
	created, parent := followLinks(filepath.Clean(path))
	missing := MissingFolder{Path: created, First: created}
	for up := filepath.Dir(created); up != parent && up != filepath.Dir(up); up = filepath.Dir(up) {
		missing.First = up
	}
	missing.Unsure = !isInHome(created) && mayLackDisk(parent)
	return missing, true
}

// isInHome reports whether path, which has no links, is in the home folder.
func isInHome(path string) bool {
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	if real, err := filepath.EvalSymlinks(home); err == nil {
		home = real
	}
	return IsInside(path, home)
}

// mayLackDisk reports whether a disk that isn't mounted may belong in the folder path, or
// right at it. Such a disk's folder is empty, and on the system's disk.
func mayLackDisk(path string) bool {
	isIn := func(folder string) bool { return IsInside(path, folder) }
	switch {
	case !onSystemDisk(path) || slices.ContainsFunc(plainFolders, isIn):
		return false
	case isSystemPath(path) || isEmptyFolder(path):
		return true
	case slices.ContainsFunc(mountFolders, isIn):
		// Root's can have the folders of several disks.
		uid, _, ok := FolderOwner(path)
		return !ok || uid == 0
	}
	return false
}

// isEmptyFolder reports whether the folder path has nothing in it, or can't be read.
func isEmptyFolder(path string) bool {
	folder, err := os.Open(path)
	if err != nil {
		return true
	}
	defer folder.Close()
	names, _ := folder.Readdirnames(1)
	return len(names) == 0
}

// followLinks returns path, which doesn't exist, with the links in it followed, and the
// folder nearest to it that exists.
func followLinks(path string) (real, parent string) {
	parent = path
	for links := 0; ; {
		rest, _ := filepath.Rel(parent, path)
		if real, err := filepath.EvalSymlinks(parent); err == nil {
			return filepath.Join(real, rest), real
		}
		if target, err := os.Readlink(parent); err == nil && links < 40 {
			links++
			if !filepath.IsAbs(target) {
				target = filepath.Join(filepath.Dir(parent), target)
			}
			path = filepath.Join(target, rest)
			parent = path
			continue
		}
		up := filepath.Dir(parent)
		if up == parent {
			return path, parent
		}
		parent = up
	}
}
