package logger

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/paths"
)

func TestFormatMsg(t *testing.T) {
	tagged := errors.New("bad value {{|App|}}")
	styled := Errorf("no app {{|App|}}%s{{[-]}}", "x")
	for _, tc := range []struct {
		name string
		msg  any
		args []any
		want string
	}{
		{"no args", "100% of {{|App|}}x", nil, "100% of {{|App|}}x"},
		{"lines", []string{"a %s", "b %d"}, []any{"x", 2}, "a x\nb 2"},
		{"an error is literal", "Failed: %v", []any{tagged}, "Failed: " + console.Literal(tagged.Error())},
		{"a styled error keeps its tags", "%v", []any{styled}, "no app {{|App|}}x{{[-]}}"},
		{"and wrapped", "%v", []any{fmt.Errorf("reading: %w", styled)}, "reading: no app {{|App|}}x{{[-]}}"},
		{"nil", "%v", []any{nil}, "<nil>"},
	} {
		args := append([]any(nil), tc.args...)
		got, rest := formatMsg(tc.msg, args)
		if got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
		if len(rest) != 0 {
			t.Errorf("%s: %v left over", tc.name, rest)
		}
		if len(args) > 0 && args[0] != tc.args[0] {
			t.Errorf("%s: the caller's args changed", tc.name)
		}
	}
	if _, rest := formatMsg("plain", []any{"key", "value"}); len(rest) != 2 {
		t.Errorf("attributes lost: %v", rest)
	}
}

func TestReportLogsAnErrorOnce(t *testing.T) {
	file := &captureHandler{}
	withHandlers(t, file)
	ctx := context.Background()

	broken := errors.New("broken")
	err := Report(ctx, broken)
	if !errors.Is(err, ErrReported) || !errors.Is(err, broken) || err.Error() != "broken" {
		t.Errorf("got %v, want the error marked as reported", err)
	}
	_ = Report(ctx, fmt.Errorf("again: %w", err))
	if err := Report(ctx, console.ErrUserAborted); !errors.Is(err, console.ErrUserAborted) || errors.Is(err, ErrReported) {
		t.Errorf("a user's choice came back as %v", err)
	}
	if err := Report(ctx, nil); err != nil || Reported(nil) != nil {
		t.Errorf("no error came back as %v", err)
	}
	if got := strings.Join(file.got, ","); got != "broken" {
		t.Errorf("logged %q, want the error once", got)
	}
}

// TestFatalReport checks a fatal error's text comes through whole when the
// report's own paths have a "%" in their links, as a space does.
func TestFatalReport(t *testing.T) {
	const env = "DS2_TEST_FATAL_DIR"
	if dir := os.Getenv(env); dir != "" {
		paths.ConfigHomeOverride, paths.StateHomeOverride = dir, dir
		slog.SetDefault(NewLogger())
		FatalWithStack(context.Background(), []string{"Failed to save.", "%v"}, errors.New("disk 100% full {{|App|}}"))
	}

	dir := filepath.Join(t.TempDir(), "with a space")
	cmd := exec.Command(os.Args[0], "-test.run=^TestFatalReport$")
	cmd.Env = append(os.Environ(), env+"="+dir)
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 1 {
		t.Fatalf("ended with %v, want exit code 1\n%s", err, out)
	}
	paths.ConfigHomeOverride = dir
	t.Cleanup(func() { paths.ConfigHomeOverride = "" })
	file, err := os.ReadFile(filepath.Join(paths.GetConfigDir(), "dockstarter2.fatal.log"))
	if err != nil {
		t.Fatal(err)
	}
	for name, report := range map[string]string{"terminal": string(out), "file": string(file)} {
		if !strings.Contains(report, "disk 100% full {{|App|}}") || strings.Contains(report, "%!") {
			t.Errorf("%s got\n%s", name, report)
		}
	}
	if !strings.Contains(string(file), "goroutine ") || strings.Contains(string(file), "goroutine unknown") {
		t.Errorf("no goroutine in\n%s", file)
	}
}
