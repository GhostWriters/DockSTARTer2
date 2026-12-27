package commands

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/GhostWriters/semstyle"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/paths"
)

// writeFile writes a file, making its folder first.
func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// useTempFolders has DS2 use folders in a new one, which it returns, with a config file
// that only has the paths.
func useTempFolders(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for override, path := range map[*string]string{
		&paths.ConfigHomeOverride:   dir,
		&paths.StateHomeOverride:    dir,
		&paths.CacheDirOverride:     filepath.Join(dir, "cache"),
		&paths.TemplatesDirOverride: filepath.Join(dir, "templates"),
	} {
		prev := *override
		*override = path
		t.Cleanup(func() { *override = prev })
	}
	writeFile(t, paths.GetConfigFilePath(), fmt.Sprintf("[paths]\nconfig_folder = '%s'\ncompose_folder = '%s'\n",
		dir, filepath.Join(dir, "compose")))
	return dir
}

// lineHandler writes the message of each log record as a line.
type lineHandler struct{ w io.Writer }

func (lineHandler) Enabled(_ context.Context, level slog.Level) bool { return level >= slog.LevelInfo }
func (h lineHandler) WithAttrs([]slog.Attr) slog.Handler             { return h }
func (h lineHandler) WithGroup(string) slog.Handler                  { return h }
func (h lineHandler) Handle(_ context.Context, r slog.Record) error {
	_, err := fmt.Fprintln(h.w, r.Message)
	return err
}

// runLine runs the commands of a command line and returns what they show, as plain
// text, up to the first error.
func runLine(t *testing.T, args ...string) (string, error) {
	t.Helper()
	groups, err := Parse(args)
	if err != nil {
		return "", err
	}
	var out bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(lineHandler{&out}))
	defer slog.SetDefault(prev)
	for _, group := range groups {
		flags := console.NewSessionFlags()
		for _, flag := range group.Flags {
			flags.Set(flag == "-y" || flags.AssumeYes(), flag == "-f" || flags.Force(), false, 0)
		}
		ctx := console.WithSessionFlags(console.WithTUIWriter(t.Context(), &out), flags)
		conf := config.LoadAppConfig()
		if err = Handler(group.Command)(&Call{Ctx: ctx, Group: &group, State: &CmdState{}, Conf: &conf}); err != nil {
			break
		}
	}
	return semstyle.ToPlain(out.String()), err
}
