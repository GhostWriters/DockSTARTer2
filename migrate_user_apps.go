package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/paths"
	"DockSTARTer2/internal/system"
)

// migrateUserAppsDir merges user templates from the config dir's
// user/apps into the compose folder's, without overwriting anything.
// .TEMPLATE is left out (the startup sync rewrites it in the new folder);
// templates that differ in both folders stay put and are warned about on
// every startup until resolved.
func migrateUserAppsDir(ctx context.Context) {
	oldDir, newDir := paths.GetLegacyUserAppsDir(), paths.GetUserAppsDir()
	if oldDir == newDir {
		return
	}
	if info, err := os.Stat(oldDir); err != nil || !info.IsDir() {
		return
	}
	from, to := console.FormatFolderPath(oldDir), console.FormatFolderPath(newDir)
	res, err := system.MergeFolder(ctx, oldDir, newDir, ".TEMPLATE")
	if err != nil {
		logger.Warn(ctx, "Failed to move user templates from '"+from+"' to '"+to+"': %v", err)
		return
	}
	if len(res.Moved) > 0 {
		logger.Notice(ctx, withList("Moved user templates from '"+from+"' to '"+to+"':", templateNames(ctx, newDir, res.Moved)))
	}
	if len(res.Removed) > 0 {
		logger.Notice(ctx, withList("Removed user templates from '"+from+"' that are identical in '"+to+"':", templateNames(ctx, newDir, res.Removed)))
	}
	if len(res.Conflicts) > 0 {
		logger.Warn(ctx, append(withList("User templates differ between '"+from+"' and '"+to+"', so the old copies were left in place:", templateNames(ctx, oldDir, res.Conflicts)),
			"DS2 uses the copies in '"+to+"'. Merge any changes into them, then delete the old copies."))
	}
}

// withList returns heading followed by one indented, quoted line per item.
func withList(heading string, items []string) []string {
	lines := []string{heading}
	for _, item := range items {
		lines = append(lines, "   '"+item+"'")
	}
	return lines
}

// templateNames styles user apps folder entries under dir: template folders
// as apps, organizational ".d" folders and stray files by name.
func templateNames(ctx context.Context, dir string, names []string) []string {
	styled := make([]string, len(names))
	for i, n := range names {
		path := filepath.Join(dir, n)
		info, err := os.Stat(path)
		switch {
		case err == nil && !info.IsDir():
			styled[i] = console.FormatFileName(n, path)
		case err != nil || strings.HasSuffix(n, ".d"):
			styled[i] = console.FormatFolderName(n, path)
		default:
			styled[i] = appenv.StyledAppName(ctx, strings.ToLower(n))
		}
	}
	return styled
}
