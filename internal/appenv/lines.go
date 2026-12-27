package appenv

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"DockSTARTer2/internal/atomicfile"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/system"
)

// varLine matches a line that sets a variable: its name, and all that's after the "=".
var varLine = regexp.MustCompile(`^\s*([A-Za-z0-9_]+)\s*=(.*)`)

// lineVar returns the name of the variable that line sets, and the literal after its "=".
func lineVar(line string) (name, literal string, ok bool) {
	m := varLine.FindStringSubmatch(line)
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

// ReadLines returns the lines of file, none if there's no such file.
func ReadLines(file string) ([]string, error) {
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	text := strings.TrimSuffix(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	if text == "" {
		return nil, nil
	}
	return strings.Split(text, "\n"), nil
}

// ReadVarLines returns the lines of file that set a variable, as NAME=literal.
func ReadVarLines(file string) ([]string, error) {
	lines, err := ReadLines(file)
	return varLines(lines), err
}

// varLines returns those of lines that set a variable, as NAME=literal.
func varLines(lines []string) []string {
	var set []string
	for _, line := range lines {
		if name, literal, ok := lineVar(line); ok {
			set = append(set, name+"="+literal)
		}
	}
	return set
}

// writeLines writes lines to file, making its folder if it has to.
func writeLines(ctx context.Context, file string, lines []string) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	text := strings.Join(lines, "\n")
	if text != "" {
		text += "\n"
	}
	if err := atomicfile.Write(file, []byte(text), 0o644); err != nil {
		return err
	}
	system.SetPermissions(ctx, file)
	return nil
}

// editLines writes what edit makes of file's lines, if that differs.
func editLines(ctx context.Context, file string, edit func(lines []string) []string) error {
	lines, err := ReadLines(file)
	if err != nil {
		return err
	}
	edited := edit(slices.Clone(lines))
	if slices.Equal(edited, lines) {
		return nil
	}
	return writeLines(ctx, file, edited)
}

// setLine returns lines with name set to literal: in the first line that sets it, any
// other one being dropped, or in a new one at the end.
func setLine(lines []string, name, literal string) []string {
	found := false
	lines = slices.DeleteFunc(lines, func(line string) bool {
		key, _, _ := lineVar(line)
		again := key == name && found
		found = found || key == name
		return again
	})
	for i, line := range lines {
		if key, _, _ := lineVar(line); key == name {
			lines[i] = name + "=" + literal
			return lines
		}
	}
	return append(lines, name+"="+literal)
}

// dropVars returns lines without those that set one of names.
func dropVars(lines []string, names ...string) []string {
	return slices.DeleteFunc(lines, func(line string) bool {
		name, _, ok := lineVar(line)
		return ok && slices.Contains(names, name)
	})
}

// appVarFile is one of an app's .env.app.* files: its own one, or that of one of its
// services, or one that some of those share.
type appVarFile struct {
	path    string
	pattern string // its template's name, as AppInstanceFile takes it
}

// appVarFiles returns the .env.app.* files that appName's template has.
func appVarFiles(appName string, conf config.AppConfig) []appVarFile {
	var files []appVarFile
	for _, pattern := range TemplateAppVarFileSuffixes(AppNameToBaseAppName(appName)) {
		name := strings.ReplaceAll(pattern, "*", strings.ToLower(appName))
		files = append(files, appVarFile{path: filepath.Join(conf.ComposeDir, name), pattern: pattern})
	}
	return files
}

// AppVarFilePaths returns the paths of the .env.app.* files that appName's template has.
func AppVarFilePaths(appName string, conf config.AppConfig) []string {
	var files []string
	for _, file := range appVarFiles(appName, conf) {
		files = append(files, file.path)
	}
	return files
}

// CopyFile copies a file from src to dst.
func CopyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0o644)
}

// SameContents reports whether two files have the same in them.
func SameContents(file1, file2 string) bool {
	data1, err1 := os.ReadFile(file1)
	data2, err2 := os.ReadFile(file2)
	return err1 == nil && err2 == nil && bytes.Equal(data1, data2)
}

// StateFolder is a folder that tells which files changed since something was done with
// them, by the copies it keeps of them.
type StateFolder string

// Changed reports whether file isn't as it was when Record was last called with name. One
// that doesn't exist counts as changed.
func (f StateFolder) Changed(file, name string) bool {
	info, err := os.Stat(file)
	if err != nil {
		return true
	}
	recorded := filepath.Join(string(f), name)
	then, err := os.Stat(recorded)
	switch {
	case err != nil:
		return true
	case info.ModTime().Equal(then.ModTime()):
		return false
	case !SameContents(file, recorded):
		return true
	}
	_ = os.Chtimes(recorded, info.ModTime(), info.ModTime())
	return false
}

// Record keeps what file is like now, as name.
func (f StateFolder) Record(file, name string) {
	info, err := os.Stat(file)
	if err != nil {
		return
	}
	recorded := filepath.Join(string(f), name)
	_ = os.MkdirAll(string(f), 0o755)
	_ = CopyFile(file, recorded)
	_ = os.Chtimes(recorded, info.ModTime(), info.ModTime())
}
