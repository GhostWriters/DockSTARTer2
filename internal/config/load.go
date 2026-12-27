package config

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/go-viper/mapstructure/v2"
	toml "github.com/pelletier/go-toml/v2"

	"DockSTARTer2/internal/atomicfile"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/lockfile"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/paths"
	"DockSTARTer2/internal/system"
)

// LoadAppConfig returns the settings: those in the config file, and the built-in
// defaults for what it leaves out. Without a file one is made first, from an
// existing DockSTARTer configuration if there is one.
//
// What can't be used of the file has its default, with a warning, and the file is
// left as it is. Folders have no such default: the ones last read are used, and
// without any PathsErr is set.
func LoadAppConfig() AppConfig {
	conf, outdated := load()
	if outdated {
		if saved, err := UpdateAppConfig(func(*AppConfig) {}); err == nil {
			return saved
		}
	}
	return conf
}

// TryLoadAppConfig returns the settings for a config file that changed, or an
// error if the file isn't whole, as while it's being edited. Unlike LoadAppConfig
// it never writes to it.
func TryLoadAppConfig() (AppConfig, error) {
	data, err := os.ReadFile(paths.GetConfigFilePath())
	if err != nil {
		return AppConfig{}, err
	}
	conf, found := parse(data)
	if len(found.lines) > 0 {
		return AppConfig{}, errors.New(strings.Join(found.lines, "\n"))
	}
	if conf.PathsErr != nil {
		return AppConfig{}, conf.PathsErr
	}
	found.report(data)
	lastPaths.Store(&conf.RawPaths)
	paths.SetComposeDir(conf.ComposeDir)
	return conf, nil
}

// lastPaths are the folders this process last read, as the config file has them.
var lastPaths atomic.Pointer[PathConfig]

// load reads the config file, making it first if there is none. outdated tells
// that the file lacks settings, or has an older layout, so saving conf changes it.
func load() (conf AppConfig, outdated bool) {
	path := paths.GetConfigFilePath()
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return createConfig(path), false
	}
	var found problems
	if err != nil {
		conf = DefaultConfig()
		conf.setPaths(conf.Paths)
		conf.PathsErr = err
		found.lines = []string{console.Literal(err.Error())}
	} else {
		conf, found = parse(data)
	}
	found.report(data)
	if conf.PathsErr == nil {
		lastPaths.Store(&conf.RawPaths)
	} else if raw := lastPaths.Load(); raw != nil {
		conf.setPaths(*raw)
		conf.PathsErr = nil
	}
	paths.SetComposeDir(conf.ComposeDir)
	if found.none() {
		saved, err := conf.fileContent()
		outdated = err == nil && !sameSettings(data, saved)
	}
	return conf, outdated
}

// sameSettings reports whether two config files have the same keys and values.
func sameSettings(a, b []byte) bool {
	var x, y map[string]any
	return toml.Unmarshal(a, &x) == nil && toml.Unmarshal(b, &y) == nil && reflect.DeepEqual(x, y)
}

// parse returns the settings in a config file's content, in any layout DS2 has
// had for it, over the built-in defaults.
func parse(data []byte) (conf AppConfig, found problems) {
	conf = DefaultConfig()
	def := conf
	data, found.lines = usableLines(data)
	var raw map[string]any
	_ = toml.Unmarshal(data, &raw)
	if err := decodeWeak(raw, &conf); err != nil {
		found.values = decodeErrors(err)
	}
	migrateToAppearance(raw, &conf)
	migrateAnsiPaletteMenuNesting(raw, &conf)
	migrateAnsiPaletteInheritGap(raw, &conf)
	migrateTintRefs(&conf)
	present := settingKeys(raw)
	if ServerTLSDefaultHook != nil {
		ServerTLSDefaultHook(&conf, present)
	}
	for _, ct := range ConnTypes {
		conf.Appearance.Ptr(ct).Sanitize(def.Appearance.ForConnType(ct), func(setting AppearanceSetting, bad string) {
			found.values = append(found.values, fmt.Sprintf("appearance.%s.%s is '{{|Var|}}%s{{[-]}}', but must be %s", ct, setting.Key, console.Literal(bad), setting.Values()))
		})
	}

	if conf.Paths.ConfigFolder == "" {
		conf.Paths.ConfigFolder = def.Paths.ConfigFolder
	}
	if conf.Paths.ComposeFolder == "" {
		conf.Paths.ComposeFolder = def.Paths.ComposeFolder
		if d := paths.DetectComposeFolder(def.Paths.ComposeFolder); d.LegacyExists && !d.CurrentExists {
			conf.Paths.ComposeFolder = d.LegacyPath
		}
	}
	conf.setPaths(conf.Paths)
	for _, folder := range []struct{ key, raw, path string }{
		{"paths.config_folder", conf.RawPaths.ConfigFolder, conf.ConfigDir},
		{"paths.compose_folder", conf.RawPaths.ComposeFolder, conf.ComposeDir},
	} {
		problem := ""
		if !filepath.IsAbs(folder.path) {
			problem = fmt.Sprintf("%s is '{{|Var|}}%s{{[-]}}', which isn't a full path", folder.key, console.Literal(folder.raw))
			found.values = append(found.values, problem)
		} else if len(found.lines) > 0 && !present[folder.key] {
			problem = found.lines[0]
		}
		if problem != "" && conf.PathsErr == nil {
			conf.PathsErr = logger.Errorf("The '{{|Var|}}%s{{[-]}}' setting can't be read from '%s': %s", folder.key, console.FormatFilePath(paths.GetConfigFilePath()), problem)
		}
	}
	return conf, found
}

// decodeWeak decodes src onto dst, converting between types where that makes sense
// ("true" to true), and leaves any field src doesn't mention untouched.
func decodeWeak(src map[string]any, dst any) error {
	decoder, err := mapstructure.NewDecoder(&mapstructure.DecoderConfig{
		WeaklyTypedInput: true,
		Result:           dst,
		TagName:          "toml",
	})
	if err != nil {
		return err
	}
	return decoder.Decode(src)
}

// decodeErrors returns the text of each error in err, from decodeWeak.
func decodeErrors(err error) []string {
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		var texts []string
		for _, e := range joined.Unwrap() {
			texts = append(texts, decodeErrors(e)...)
		}
		return texts
	}
	if inner := errors.Unwrap(err); inner != nil {
		if _, ok := inner.(interface{ Unwrap() []error }); ok {
			return decodeErrors(inner)
		}
	}
	return []string{console.Literal(err.Error())}
}

// settingKeys returns the keys in raw, each with the names of its tables before it
// ("server.web.tls").
func settingKeys(raw map[string]any) map[string]bool {
	keys := map[string]bool{}
	var add func(table map[string]any, prefix string)
	add = func(table map[string]any, prefix string) {
		for key, value := range table {
			if sub, ok := value.(map[string]any); ok {
				add(sub, prefix+key+".")
			} else {
				keys[prefix+key] = true
			}
		}
	}
	add(raw, "")
	return keys
}

// setPaths uses raw, as the config file has them, for the folders.
func (conf *AppConfig) setPaths(raw PathConfig) {
	conf.RawPaths = raw
	conf.Paths.ConfigFolder = filepath.Clean(ExpandVariables(raw.ConfigFolder))
	conf.Paths.ComposeFolder = filepath.Clean(ExpandVariables(raw.ComposeFolder))
	conf.ConfigDir = conf.Paths.ConfigFolder
	conf.ComposeDir = conf.Paths.ComposeFolder
}

// filePaths returns the folders as the config file gets them: the way it had them,
// or, for one that changed, with a variable for a folder it's in.
func (conf AppConfig) filePaths() PathConfig {
	form := func(path, raw string) string {
		if raw != "" && filepath.Clean(ExpandVariables(raw)) == filepath.Clean(ExpandVariables(path)) {
			return raw
		}
		return CollapseVariables(path)
	}
	return PathConfig{
		ConfigFolder:  form(conf.Paths.ConfigFolder, conf.RawPaths.ConfigFolder),
		ComposeFolder: form(conf.Paths.ComposeFolder, conf.RawPaths.ComposeFolder),
	}
}

// fileContent returns conf as the content of a config file.
func (conf AppConfig) fileContent() ([]byte, error) {
	conf.Paths = conf.filePaths()
	return toml.Marshal(conf)
}

// problems are the parts of a config file that can't be used.
type problems struct {
	lines  []string // lines that aren't TOML
	values []string // settings with a value they can't have
}

func (p problems) none() bool { return len(p.lines) == 0 && len(p.values) == 0 }

var (
	reportedMu sync.Mutex
	reported   string // the problems last warned about, with the content they were in
)

// report warns about p, found in a config file with the content data, unless that
// was the last thing it warned about: the file is read again and again.
func (p problems) report(data []byte) {
	if p.none() {
		return
	}
	text := append([]string{"These parts of the config file '" + console.FormatFilePath(paths.GetConfigFilePath()) + "' can't be used:"}, p.lines...)
	text = append(text, p.values...)
	message := strings.Join(text, "\n   ")
	reportedMu.Lock()
	defer reportedMu.Unlock()
	if seen := message + "\n" + string(data); seen != reported {
		reported = seen
		logger.Warn(context.Background(), message)
	}
}

// maxBadLines is how many times usableLines looks for a bad line, before it takes
// the file for something other than a config file.
const maxBadLines = 20

// usableLines returns data with the lines that aren't valid TOML left empty, and
// what's wrong with each. A table whose heading is one of them loses all of its
// lines, since they'd go to the table before it.
func usableLines(data []byte) (usable []byte, bad []string) {
	lines := bytes.SplitAfter(data, []byte("\n"))
	heading := func(i int) bool { return bytes.HasPrefix(bytes.TrimSpace(lines[i]), []byte("[")) }
	blank := func(i int) bool { return len(bytes.TrimSpace(lines[i])) == 0 }
	for {
		usable = bytes.Join(lines, nil)
		err := toml.Unmarshal(usable, &map[string]any{})
		if err == nil {
			return usable, bad
		}
		if len(bad) == maxBadLines {
			return nil, append(bad, "The rest of it isn't used either.")
		}
		first := badLine(lines, err)
		// Something left open is only noticed further down.
		for first > 0 && blank(first) {
			first--
		}
		last := first
		if heading(first) {
			for last+1 < len(lines) && !heading(last+1) {
				last++
			}
			for last > first && blank(last) {
				last--
			}
		}
		where := fmt.Sprintf("Line %d", first+1)
		if last > first {
			where = fmt.Sprintf("Lines %d to %d", first+1, last+1)
		}
		bad = append(bad, where+": "+console.Literal(strings.TrimPrefix(err.Error(), "toml: ")))
		for i := first; i <= last; i++ {
			lines[i] = []byte("\n")
		}
	}
}

// badLine returns the index of the line that err, from decoding lines, is about.
func badLine(lines [][]byte, err error) int {
	var decode *toml.DecodeError
	if errors.As(err, &decode) {
		row, _ := decode.Position()
		return min(max(row-1, 0), len(lines)-1)
	}
	// A key or table that's there twice has no position. It ends the shortest part of
	// the file with the same error.
	return min(sort.Search(len(lines), func(i int) bool {
		partErr := toml.Unmarshal(bytes.Join(slices.Clone(lines[:i+1]), nil), &map[string]any{})
		return partErr != nil && partErr.Error() == err.Error()
	}), len(lines)-1)
}

// BrokenSuffix is what the name of the copy ends in that saving keeps of a config file
// with lines that can't be read.
const BrokenSuffix = ".broken"

// saveAppConfig writes conf to the config file. The folders are written the way the
// file had them (e.g. with ${XDG_CONFIG_HOME}), so that the file stays portable.
func saveAppConfig(conf AppConfig) error {
	if conf.PathsErr != nil {
		return conf.PathsErr
	}
	content, err := conf.fileContent()
	if err != nil {
		return err
	}
	ctx := context.Background()
	path := paths.GetConfigFilePath()
	system.MakeFolder(ctx, filepath.Dir(path), 0700)
	if old, err := os.ReadFile(path); err == nil {
		if _, bad := usableLines(old); len(bad) > 0 {
			backup := path + BrokenSuffix
			if err := atomicfile.Write(backup, old, 0600); err != nil {
				return err
			}
			logger.Notice(ctx, "The config file had lines that can't be read. It's kept as '"+console.FormatFilePath(backup)+"'.")
		}
	}
	return atomicfile.Write(path, content, 0600)
}

// updateMu has the sessions of this process take turns, should the lock file not
// do it.
var updateMu sync.Mutex

// UpdateAppConfig changes the settings in the config file, and returns them. mutate
// gets them as they are in the file now. It must only touch those that it's about,
// not set all of them from a copy loaded earlier: another process or session may
// have changed others since.
func UpdateAppConfig(mutate func(*AppConfig)) (AppConfig, error) {
	updateMu.Lock()
	defer updateMu.Unlock()
	if unlock, err := lockfile.Lock(filepath.Join(paths.GetLocksDir(), "config.lock"), 2*time.Second); err == nil {
		defer unlock()
	} else {
		logger.Debug(context.Background(), "Changing the config file without its lock: %v", err)
	}
	conf, _ := load()
	mutate(&conf)
	if err := saveAppConfig(conf); err != nil {
		return conf, err
	}
	conf.setPaths(conf.filePaths())
	paths.SetComposeDir(conf.ComposeDir)
	return conf, nil
}

// SaveSetcapAnswer saves whether the user wants the file capabilities kept on
// the binary, as answered or set with an option.
func SaveSetcapAnswer(ctx context.Context, enabled bool) {
	conf := LoadAppConfig()
	if conf.System.SetcapAsked && conf.System.AutoSetcap == enabled {
		return
	}
	if _, err := UpdateAppConfig(func(conf *AppConfig) {
		conf.System.SetcapAsked = true
		conf.System.AutoSetcap = enabled
	}); err != nil {
		logger.Warn(ctx, "Failed to save the auto_setcap setting: %v", err)
	}
}
