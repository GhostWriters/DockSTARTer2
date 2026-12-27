package system

import (
	"context"
	"errors"
	"io/fs"
	"os"

	"DockSTARTer2/internal/console"
	dsexec "DockSTARTer2/internal/exec"
	"DockSTARTer2/internal/logger"
)

// MakeFolder creates the folder dir, with those it's in, unless it exists. A file
// in its place is removed. Failing to do so ends the program.
func MakeFolder(ctx context.Context, dir string, mode os.FileMode) (created bool) {
	info, err := os.Stat(dir)
	if err == nil && info.IsDir() {
		return false
	}
	if err == nil {
		logger.Info(ctx, "Removing existing file '"+console.FormatFilePath(dir)+"' before folder can be created.")
		if err := os.Remove(dir); err != nil {
			logger.FatalWithStack(ctx, []string{
				"Failed to remove existing file.",
				"Failing command: {{|FailingCommand|}}rm -f \"%s\"{{[-]}}",
			}, console.Literal(dir))
		}
	}
	logger.Notice(ctx, "Creating folder '"+console.FormatFolderPath(dir)+"'.")
	if err := os.MkdirAll(dir, mode); err != nil {
		logger.FatalWithStack(ctx, []string{
			"Failed to create folder.",
			"Failing command: {{|FailingCommand|}}mkdir -p \"%s\"{{[-]}}",
		}, console.Literal(dir))
	}
	return true
}

// TryMakeFolder creates the folder dir, with those it's in, by sudo if this process may
// not. It returns the error instead of ending the program.
func TryMakeFolder(ctx context.Context, dir string) error {
	err := os.MkdirAll(dir, 0o755)
	if errors.Is(err, fs.ErrPermission) {
		return dsexec.Sudo(ctx, "mkdir", "-p", dir)
	}
	return err
}

// IsFolder reports whether path is a folder.
func IsFolder(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
