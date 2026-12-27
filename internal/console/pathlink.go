package console

import "github.com/GhostWriters/semstyle"

// These are semstyle's functions for the text of a file or folder, linked to it where
// that's of use (see BlockFileLinks).

func FormatFilePath(path string) string {
	return semstyle.FormatFilePath(path)
}

func FormatFolderPath(path string) string {
	return semstyle.FormatFolderPath(path)
}

func FormatFileName(name, path string) string {
	return semstyle.FormatFileName(name, path)
}

func FormatFolderName(name, path string) string {
	return semstyle.FormatFolderName(name, path)
}

func FormatFile(tag, path string, name ...string) string {
	return semstyle.FormatFile(tag, path, name...)
}

func FormatUserFolderPath(baseDir, fullPath string) string {
	return semstyle.FormatUserFolderPath(baseDir, fullPath)
}

func FormatUserFilePath(baseDir, fullPath string) string {
	return semstyle.FormatUserFilePath(baseDir, fullPath)
}
