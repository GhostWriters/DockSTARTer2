package classic

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/paths"
)

// sensitivePaths returns the files that a session of DS2's own server gets no hold of
// with a "!" or "!!" command, besides what isSensitive knows by its place: those with
// a password's hash or a private key in them, and the list of who may log in.
func sensitivePaths() []string {
	server := config.LoadAppConfig().Server
	_, certKey := server.Web.CertPaths()
	var ownCertKey string // of the web server's self-signed certificate (see sip.DefaultCertDir)
	if dir, err := os.UserConfigDir(); err == nil {
		ownCertKey = filepath.Join(dir, "sip", "sip.key")
	}
	files := []string{
		paths.GetConfigFilePath(),
		paths.GetConfigFilePath() + config.BrokenSuffix,
		server.HostKeyPath(),
		certKey,
		ownCertKey,
		server.Auth.KeysPath(),
		"/etc/shadow",
		"/etc/gshadow",
	}
	return slices.DeleteFunc(files, func(path string) bool { return path == "" })
}

// findSensitivePathArg returns the first word of argv that names one of the
// sensitivePaths, or something in DS2's locks folder or in a .ssh one, "" if none does.
// Links to one count too, and so does every "file:" address: curl has ways of its own to
// write the path in one.
//
// It's not meant to stop everything: a folder that has one of these files somewhere in
// it can still be copied or removed as a whole. Without that, not even the home folder
// could be used.
func findSensitivePathArg(argv []string) string {
	files := sensitivePaths()
	for _, arg := range argv {
		if strings.Contains(strings.ToLower(arg), "file:") || slices.ContainsFunc(pathsIn(arg), func(path string) bool { return isSensitive(path, files) }) {
			return arg
		}
	}
	return ""
}

// pathsIn returns what may be a path in an argument: all of it, as well as what comes
// after an option ("--file=x", "-fx") or an "@".
func pathsIn(arg string) []string {
	found := []string{arg}
	for _, before := range []string{"=", "@"} {
		if _, path, ok := strings.Cut(arg, before); ok {
			found = append(found, path)
		}
	}
	if len(arg) > 2 && arg[0] == '-' && arg[1] != '-' {
		found = append(found, arg[2:])
	}
	if i := strings.Index(arg, "/"); i > 0 {
		found = append(found, arg[i:])
	}
	return found
}

// isSensitive reports whether path is one of files, one of the server's request files,
// or in DS2's locks folder or a .ssh one.
func isSensitive(path string, files []string) bool {
	path, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	if slices.Contains(strings.Split(path, string(filepath.Separator)), ".ssh") ||
		isIn(path, filepath.Clean(paths.GetLocksDir())) || isStopRequest(path) {
		return true
	}
	info, infoErr := os.Stat(path)
	return slices.ContainsFunc(files, func(file string) bool {
		if abs, err := filepath.Abs(file); err == nil && abs == path {
			return true
		}
		if infoErr != nil {
			return false
		}
		other, err := os.Stat(file)
		return err == nil && os.SameFile(info, other)
	})
}

// isIn reports whether path is folder or something in it, both being absolute and
// clean.
func isIn(path, folder string) bool {
	return path == folder || strings.HasPrefix(path, folder+string(filepath.Separator))
}

// isStopRequest reports whether path is a file that makes a server stop when it's there
// (see sessionlocks.RequestStop).
func isStopRequest(path string) bool {
	name := filepath.Base(path)
	return filepath.Dir(path) == filepath.Clean(paths.GetStateDir()) &&
		strings.HasPrefix(name, "stop.") && strings.HasSuffix(name, ".request")
}

// styleBlockedPathArg returns arg styled as a file or folder in a message. It's no
// link, as the console has just refused to touch it.
func styleBlockedPathArg(arg string) string {
	if info, err := os.Stat(arg); err == nil && info.IsDir() {
		return console.FormatFolderName(arg, "")
	}
	return console.FormatFileName(arg, "")
}
