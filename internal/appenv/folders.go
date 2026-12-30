package appenv

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/system"
)

// AppFolder is a folder that apps use: its name as its .folders file has it, blank if none
// does, its path, and the user and group that own it.
type AppFolder struct {
	Name, Path string
	UID, GID   int
}

// folderGroup is folders with the same owner: User has a UID, or "UID:GID", and is nil for
// those of defaultOwner. All of it can have .env's variables, which are also all that an
// app's mounts can have.
type folderGroup struct {
	User  any      `toml:"user"`
	Paths []string `toml:"paths"`
}

// AppFolders returns the folders of appName, in the order of folderGroups. The last group
// that a folder is in has its owner. One that can't be used is skipped with a warning.
func AppFolders(ctx context.Context, appNameRaw string, conf config.AppConfig) ([]AppFolder, error) {
	appName := strings.ToLower(appNameRaw)
	groups, err := folderGroups(ctx, appName)
	if err != nil {
		return nil, fmt.Errorf("failed to get folders template for %s: %w", appName, err)
	}
	if len(groups) == 0 {
		return nil, nil
	}
	vars, err := ListVars(filepath.Join(conf.ComposeDir, constants.EnvFileName))
	if err != nil {
		return nil, err
	}
	uid, gid := defaultOwner(vars)
	// An empty one is as good as unset: "${EMPTY}/app" isn't "/app".
	maps.DeleteFunc(vars, func(_, value string) bool { return value == "" })

	var folders []AppFolder
	skipped := map[string]bool{}
	for _, group := range groups {
		folder := AppFolder{UID: uid, GID: gid}
		if group.User != nil {
			user := fmt.Sprint(group.User)
			if !folder.setOwner(ExpandVars(user, vars), gid) {
				logger.Warn(ctx, "The user '{{|User|}}%s{{[-]}}' for folders of '{{|App|}}%s{{[-]}}' isn't valid. It has to be like '1000' or '1000:1000'.",
					console.Literal(user), GetNiceName(ctx, appName))
			}
		}
		for _, name := range group.Paths {
			path := ExpandVars(name, vars)
			var problem string
			switch {
			case strings.Contains(path, "${"):
				problem = "uses a variable that isn't set"
			case !filepath.IsAbs(path) && !strings.HasPrefix(path, "/"):
				problem = "isn't a full path"
			}
			if problem != "" {
				if !skipped[name] {
					logger.Warn(ctx, "The folder '{{|Folder|}}%s{{[-]}}' of '{{|App|}}%s{{[-]}}' %s.", console.Literal(name), GetNiceName(ctx, appName), problem)
				}
				skipped[name] = true
				continue
			}
			folder.Name, folder.Path = name, filepath.Clean(path)
			if i := slices.IndexFunc(folders, func(f AppFolder) bool { return f.Path == folder.Path }); i >= 0 {
				folders[i] = folder
			} else {
				folders = append(folders, folder)
			}
		}
	}
	return folders, nil
}

// folderGroups returns the folders of appName: those of its .folders file, which has all of
// them and one on each line, and then those of its .folders.toml file, which has the ones
// for other users.
func folderGroups(ctx context.Context, appName string) ([]folderGroup, error) {
	file, err := AppInstanceFile(ctx, appName, "*.folders")
	if err != nil {
		return nil, err
	}
	var all folderGroup
	if fileExists(file) {
		lines, err := ReadLines(file)
		if err != nil {
			return nil, err
		}
		for _, line := range lines {
			if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
				all.Paths = append(all.Paths, line)
			}
		}
	}
	groups, err := readFolderGroups(ctx, appName)
	if len(all.Paths) > 0 {
		groups = append([]folderGroup{all}, groups...)
	}
	return groups, err
}

// readFolderGroups returns the [[folders]] tables of appName's .folders.toml file, and warns
// about what can't be used of it.
func readFolderGroups(ctx context.Context, appName string) ([]folderGroup, error) {
	const name = "*.folders.toml"
	file, err := AppInstanceFile(ctx, appName, name)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(file)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var content struct {
		Folders []folderGroup `toml:"folders"`
	}
	err = toml.NewDecoder(bytes.NewReader(data)).DisallowUnknownFields().Decode(&content)
	if err == nil {
		return content.Folders, nil
	}

	// The template is the one to correct. The instance's file has the same lines.
	template := console.FormatFilePath(TemplateFile(appName, name))
	var unknown *toml.StrictMissingError
	if errors.As(err, &unknown) {
		for _, setting := range unknown.Errors {
			logger.Warn(ctx, "'%s' has the setting '%s', which isn't valid.", template, console.Literal(strings.Join(setting.Key(), ".")))
		}
		return content.Folders, nil
	}
	problem := strings.TrimPrefix(err.Error(), "toml: ")
	var decode *toml.DecodeError
	if errors.As(err, &decode) {
		line, _ := decode.Position()
		problem = fmt.Sprintf("line %d: %s", line, problem)
	}
	logger.Warn(ctx, "'%s' can't be used: %s", template, console.Literal(problem))
	return nil, nil
}

// setOwner sets f's owner to "UID:GID", or to "UID" with gid as the group. It returns
// false, and changes nothing, if text is neither.
func (f *AppFolder) setOwner(text string, gid int) bool {
	user, group, found := strings.Cut(text, ":")
	if !found {
		group = strconv.Itoa(gid)
	}
	uid, errUser := strconv.ParseUint(user, 10, 31)
	newGID, errGroup := strconv.ParseUint(group, 10, 31)
	if errUser != nil || errGroup != nil {
		return false
	}
	f.UID, f.GID = int(uid), int(newGID)
	return true
}

// defaultOwner returns the user and group that apps run as: the PUID and PGID in vars, or
// those running DS2 unless both are set and neither is root's.
func defaultOwner(vars map[string]string) (uid, gid int) {
	var owner AppFolder
	if !owner.setOwner(vars["PUID"]+":"+vars["PGID"], 0) || owner.UID == 0 || owner.GID == 0 {
		return system.GetIDs()
	}
	return owner.UID, owner.GID
}

// DefaultOwner returns the user and group that apps run as.
func DefaultOwner(conf config.AppConfig) (uid, gid int, err error) {
	vars, err := ListVars(filepath.Join(conf.ComposeDir, constants.EnvFileName))
	if err != nil {
		return 0, 0, err
	}
	uid, gid = defaultOwner(vars)
	return uid, gid, nil
}

// CreateFolders creates those of folders that don't exist yet, and gives them their owner.
// The other folders created for them belong to the user and group that apps run as. One of
// a .folders file that's there already, but unused (isUnused), gets its owner too.
func CreateFolders(ctx context.Context, folders []AppFolder, conf config.AppConfig) error {
	uid, gid, err := DefaultOwner(conf)
	if err != nil {
		return err
	}
	var missing, toOwn []AppFolder
	created := map[string]system.MissingFolder{}
	owned := map[string]bool{}
	for _, folder := range folders {
		if found, ok := system.FindMissingFolder(folder.Path); ok {
			folder.Path = found.Path
			if !owned[folder.Path] {
				missing = append(missing, folder)
				created[folder.Path] = found
				owned[folder.Path] = true
			}
		} else if folder.Name != "" && folder.isUnused(conf) {
			logger.Notice(ctx, "Changing the owner of the empty folder '%s' to user '{{|User|}}%d{{[-]}}' and group '{{|User|}}%d{{[-]}}'",
				console.FormatFolderPath(folder.Path), folder.UID, folder.GID)
			toOwn = append(toOwn, folder)
		}
	}

	if len(missing) > 0 {
		logger.Notice(ctx, "Creating the folders that the apps need:")
	}
	for _, folder := range missing {
		logger.Notice(ctx, "\t"+console.FormatFolderPath(folder.Path))
	}
	for _, folder := range missing {
		if err := system.TryMakeFolder(ctx, folder.Path); err != nil {
			logger.Warn(ctx, []string{
				"Could not create folder '%s'",
				"Failing command: {{|FailingCommand|}}mkdir -p \"%s\"{{[-]}}",
			}, console.FormatFolderPath(folder.Path), console.Literal(folder.Path))
			continue
		}
		for _, path := range created[folder.Path].Folders() {
			if !owned[path] {
				owned[path] = true
				toOwn = append(toOwn, AppFolder{Path: path, UID: uid, GID: gid})
			}
		}
		toOwn = append(toOwn, folder)
	}

	// This is done last, as a folder may not be writable any more once it has its owner.
	for _, folder := range toOwn {
		if err := system.SetOwner(ctx, folder.Path, folder.UID, folder.GID); err != nil {
			logger.Warn(ctx, "Could not set the owner of folder '%s' to user '{{|User|}}%d{{[-]}}' and group '{{|User|}}%d{{[-]}}': %v",
				console.FormatFolderPath(folder.Path), folder.UID, folder.GID, err)
		}
	}
	return nil
}

// isUnused reports whether f is empty and, instead of to its owner, still belongs to root,
// as the folders that Docker creates do, or to the user that runs DS2 or the apps.
func (f AppFolder) isUnused(conf config.AppConfig) bool {
	uid, gid, ok := system.FolderOwner(f.Path)
	if !ok || uid == f.UID && gid == f.GID {
		return false
	}
	account, _ := system.GetIDs()
	puid, _ := Get("PUID", filepath.Join(conf.ComposeDir, constants.EnvFileName))
	if !slices.Contains([]string{"0", strconv.Itoa(account), puid}, strconv.Itoa(uid)) {
		return false
	}
	entries, err := os.ReadDir(f.Path)
	return err == nil && len(entries) == 0
}

// IsClosed reports whether f is an empty folder of root's that its owner can't write to, as
// Docker creates them, and as the folder of a disk that isn't mounted is.
func (f AppFolder) IsClosed() bool {
	path, err := filepath.EvalSymlinks(f.Path)
	if err != nil {
		return false
	}
	uid, gid, ok := system.FolderOwner(path)
	if !ok || uid != 0 || f.UID == 0 {
		return false
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode()&0o002 != 0 || gid == f.GID && info.Mode()&0o020 != 0 {
		return false
	}
	entries, err := os.ReadDir(path)
	return err == nil && len(entries) == 0
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
