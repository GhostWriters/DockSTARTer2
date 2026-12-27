package logger

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"charm.land/lipgloss/v2"
	charmlog "charm.land/log/v2"
	semstyle "github.com/GhostWriters/semstyle/lg"
	"github.com/charmbracelet/colorprofile"

	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/paths"
	"DockSTARTer2/internal/version"
)

// TUIMode keeps log lines off the terminal while the menus own it.
var TUIMode atomic.Bool

type shownKey struct{}

// AlreadyShown returns a context for logging what ctx's work has shown in its own way:
// the lines go to the log file and the log panels, but not where its output goes. A
// fatal error does.
func AlreadyShown(ctx context.Context) context.Context {
	return context.WithValue(ctx, shownKey{}, true)
}

// isShown reports whether ctx is one of AlreadyShown's.
func isShown(ctx context.Context) bool { return ctx.Value(shownKey{}) != nil }

// logSubs holds one queue per active subscriber (one per concurrent session's
// log/console panel). A single shared channel would mean every session's panel
// goroutine competes to read the SAME line -- in a server-daemon process serving
// multiple concurrent SSH/web sessions, each log line would go to whichever
// session's goroutine happened to win that particular read, silently splitting
// one line's worth of output across unrelated sessions instead of delivering it
// to all of them.
var (
	logSubMu sync.Mutex
	logSubs  = make(map[*lineQueue]struct{})
)

// LogLine is a TUI-formatted log line as subscribers receive it: Text, and ASCII
// when its producer built a version without line characters (Lines), "" when not.
// Each log panel shows the one its session's line characters setting picks.
type LogLine struct {
	Text  string
	ASCII string
}

// For returns the version of the line to show with line characters on or off.
func (l LogLine) For(lineChars bool) string {
	if !lineChars && l.ASCII != "" {
		return l.ASCII
	}
	return l.Text
}

// LevelStyleFunc is a function that returns a styled string for a log level tag.
// This is set by main.go to avoid import cycles.
var LevelStyleFunc func(tag string, label string) lipgloss.Style

// SubscribeLogLines returns a channel with every log line from now on, this process's and
// those that others send it (ListenForLogs), as the menus show them, and what ends that
// and closes the channel. Lines wait in a queue of the subscriber's own, so none are lost
// and a slow reader doesn't hold up others. Each receive has all of the lines waiting, up
// to maxTakeLines.
func SubscribeLogLines() (ch <-chan []LogLine, unsubscribe func()) {
	q := newLineQueue()
	c := make(chan []LogLine)
	done := make(chan struct{})
	logSubMu.Lock()
	logSubs[q] = struct{}{}
	logSubMu.Unlock()
	go func() {
		defer close(c)
		for {
			lines, finished := q.take()
			if len(lines) > 0 {
				select {
				case c <- lines:
				case <-done:
					return
				}
				continue
			}
			if finished {
				return
			}
			select {
			case <-q.ready:
			case <-done:
				return
			}
		}
	}()
	var once sync.Once
	return c, func() {
		once.Do(func() {
			logSubMu.Lock()
			delete(logSubs, q)
			logSubMu.Unlock()
			q.close()
			close(done)
		})
	}
}

// publishLogLine queues line for every current subscriber. It never blocks.
func publishLogLine(line LogLine) {
	logSubMu.Lock()
	defer logSubMu.Unlock()
	for q := range logSubs {
		q.push(line)
	}
}

// logFilePath and logDir are set during NewLogger so fatal/cleanup paths use the same location.
var logFilePath string
var logDir string

// GetLogFilePath returns the path to the current log file (empty if not yet initialized).
func GetLogFilePath() string {
	return logFilePath
}

// GetFatalLogFilePath returns the path to the fatal-crash log file (empty if
// not yet initialized).
func GetFatalLogFilePath() string {
	if logDir == "" {
		return ""
	}
	appName := strings.ToLower(version.ApplicationName)
	return filepath.Join(logDir, appName+".fatal.log")
}

// Helper to resolve message from any type to string
func resolveMsg(msg any) string {
	switch v := msg.(type) {
	case string:
		return v
	case []string:
		return strings.Join(v, "\n")
	case []any:
		var parts []string
		for _, item := range v {
			parts = append(parts, resolveMsg(item))
		}
		return strings.Join(parts, "\n")
	default:
		return fmt.Sprint(v)
	}
}

// formatMsg resolves msg to its text and fills args in, with an error among
// them written as ErrorText has it. It returns the args if the text has no
// place for any.
func formatMsg(msg any, args []any) (string, []any) {
	text := resolveMsg(msg)
	if len(args) == 0 || !strings.Contains(text, "%") {
		return text, args
	}
	args = slices.Clone(args)
	for i, arg := range args {
		if err, ok := arg.(error); ok {
			args[i] = ErrorText(err)
		}
	}
	return fmt.Sprintf(text, args...), nil
}

// Internal helper to split multi-line messages (legacy for auto-timestamp)
func log(ctx context.Context, level slog.Level, msg any, args ...any) {
	logAt(ctx, time.Now(), level, msg, args...)
}

// Internal helper to log with a specific timestamp
func logAt(ctx context.Context, t time.Time, level slog.Level, msg any, args ...any) {
	h := slog.Default().Handler()
	if !h.Enabled(ctx, level) {
		return
	}

	msgStr, args := formatMsg(msg, args)
	lines := strings.Split(msgStr, "\n")
	for i, line := range lines {
		r := slog.NewRecord(t, level, line, 0)
		if i == 0 {
			r.Add(args...)
		}
		_ = h.Handle(ctx, r)
	}
}

// asciiAttr is the key of the attribute that carries a record's version without line
// characters (Lines). The handlers take it off before a record is written.
const asciiAttr = "ds2.ascii"

// Lines logs each of lines as its own record at level. ascii, when not nil, holds
// their versions without line characters, line for line: the log file gets those,
// the console, a program box and each log panel whichever their line characters
// setting picks. When ascii's length differs from lines', it's ignored. The lines
// are written as they are: no format arguments, and none is split.
func Lines(ctx context.Context, level slog.Level, lines, ascii []string) {
	h := slog.Default().Handler()
	if !h.Enabled(ctx, level) {
		return
	}
	if len(ascii) != len(lines) {
		ascii = nil
	}
	t := time.Now()
	for i, line := range lines {
		r := slog.NewRecord(t, level, line, 0)
		if ascii != nil && ascii[i] != line {
			r.AddAttrs(slog.String(asciiAttr, ascii[i]))
		}
		_ = h.Handle(ctx, r)
	}
}

// recordMessage returns r's message as shown with line characters on or off: off,
// its version without them when it has one.
func recordMessage(r slog.Record, lineChars bool) string {
	msg := r.Message
	if !lineChars {
		r.Attrs(func(a slog.Attr) bool {
			if a.Key == asciiAttr {
				msg = a.Value.String()
				return false
			}
			return true
		})
	}
	return msg
}

// FormatLevel returns a consistent 6-character string for log levels.
func FormatLevel(level slog.Level) string {
	switch level {
	case LevelTrace:
		return "TRACE "
	case LevelDebug:
		return "DEBUG "
	case LevelInfo:
		return "INFO  "
	case LevelNotice:
		return "NOTICE"
	case LevelWarn:
		return "WARN  "
	case LevelError:
		return "ERROR "
	case LevelFatal:
		return "FATAL "
	default:
		return level.String()
	}
}

// Custom log levels to match DockSTARTer
const (
	LevelTrace  = slog.Level(-8)
	LevelDebug  = slog.LevelDebug
	LevelInfo   = slog.Level(-2)
	LevelNotice = slog.LevelInfo
	LevelWarn   = slog.LevelWarn
	LevelError  = slog.LevelError
	LevelFatal  = slog.Level(12)
)

// LevelVar allows dynamic changing of the log level
var LevelVar = new(slog.LevelVar)
var FileLevelVar = new(slog.LevelVar)

// Package-level logger instances kept for dynamic level updates via SetLevel.
var consoleLogger *charmlog.Logger
var fileLogger *charmlog.Logger

func init() {
	LevelVar.Set(LevelNotice)
	FileLevelVar.Set(LevelTrace) // File always receives all logs regardless of console level

	// Register global abort handler for console prompts
	console.AbortHandler = func(ctx context.Context) {
		Error(ctx, "User aborted via CTRL-C")
	}

	// The URL semantic tag renders its content (up to the next reset) as a terminal
	// hyperlink. The styling engine no longer hardcodes this, so DS2 opts in here.
	semstyle.RegisterHyperlinkTag("URL")
}

func SetLevel(level slog.Level) {
	LevelVar.Set(level)
	if consoleLogger != nil {
		consoleLogger.SetLevel(charmlog.Level(level))
	}
	// File level is always Trace — flags only affect console output.
}

// SetColorProfile forces the color profile for the console logger.
func SetColorProfile(profile colorprofile.Profile) {
	if consoleLogger != nil {
		consoleLogger.SetColorProfile(profile)
	}
}

// timestampTagName is the semantic tag name for a log line's timestamp,
// used by buildConsoleStyles and TUIHandler (logger_handlers.go).
const timestampTagName = "Timestamp"

// allLevels lists every level in display order, used by buildConsoleStyles
// and TUIHandler.
var allLevels = []slog.Level{LevelTrace, LevelDebug, LevelInfo, LevelNotice, LevelWarn, LevelError, LevelFatal}

// levelTagName returns the semantic tag name for a log level (case-
// insensitively matches a field in console.Styles), or "" for an unknown
// level. Used by buildConsoleStyles and TUIHandler.
func levelTagName(level slog.Level) string {
	switch level {
	case LevelTrace:
		return "Trace"
	case LevelDebug:
		return "Debug"
	case LevelInfo:
		return "Info"
	case LevelNotice:
		return "Notice"
	case LevelWarn:
		return "Warn"
	case LevelError:
		return "Error"
	case LevelFatal:
		return "Fatal"
	default:
		return ""
	}
}

// buildConsoleStyles returns level styles using lipgloss colors.
// Colors are auto-stripped by charmbracelet/log when the output is not a TTY.
func buildConsoleStyles() *charmlog.Styles {
	st := charmlog.DefaultStyles()
	if LevelStyleFunc != nil {
		st.Timestamp = LevelStyleFunc("{{|"+timestampTagName+"|}}", "")
	}

	for _, lvl := range allLevels {
		label := "[" + FormatLevel(lvl) + "]"
		if LevelStyleFunc != nil {
			st.Levels[charmlog.Level(lvl)] = LevelStyleFunc("{{|"+levelTagName(lvl)+"|}}", label)
		} else {
			st.Levels[charmlog.Level(lvl)] = lipgloss.NewStyle().SetString(label)
		}
	}

	return st
}

func NewLogger() *slog.Logger {
	// The profile comes from stderr itself, which the viewport writes to.
	consoleLogger = charmlog.NewWithOptions(os.Stderr, charmlog.Options{
		Level:           charmlog.Level(LevelVar.Level()),
		TimeFormat:      "2006-01-02 15:04:05",
		ReportTimestamp: true,
	})
	consoleLogger.SetOutput(console.GlobalViewport)
	consoleLogger.SetStyles(buildConsoleStyles())
	consoleHandler := &TagProcessorHandler{base: consoleLogger, mode: "ansi"}

	// Configure File Handler (No Color)
	logDir = paths.GetConfigDir()
	if err := os.MkdirAll(logDir, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create config directory: %v\n", err)
	}

	appName := strings.ToLower(version.ApplicationName)
	logFilePath = filepath.Join(logDir, appName+".log")

	// Open file in Append mode
	wFile, err := os.OpenFile(logFilePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to open log file: %v\n", err)
	}

	handlers := []slog.Handler{
		consoleHandler,
		&TUIHandler{level: LevelDebug, global: true},
		&TUIHandler{level: LevelVar, global: false},
		&forwardHandler{level: LevelDebug}, // sends only once StartForwarding has run
	}

	if wFile != nil {
		fmt.Fprintln(wFile, version.ApplicationName+" Log")

		// File handler: charmbracelet/log auto-strips colors for non-TTY writers.
		fileLogger = charmlog.NewWithOptions(wFile, charmlog.Options{
			Level:           charmlog.Level(FileLevelVar.Level()),
			TimeFormat:      "2006-01-02 15:04:05",
			ReportTimestamp: true,
		})
		fileLogger.SetStyles(buildConsoleStyles())
		fileHandler := &TagProcessorHandler{base: fileLogger, mode: "strip"}
		handlers = append(handlers, fileHandler)
	}

	return slog.New(&FanoutHandler{handlers: handlers})
}

// Global helpers for custom levels that don't satisfy standard slog methods
func Trace(ctx context.Context, msg any, args ...any) {
	log(ctx, LevelTrace, msg, args...)
}

func Debug(ctx context.Context, msg any, args ...any) {
	log(ctx, LevelDebug, msg, args...)
}

func Info(ctx context.Context, msg any, args ...any) {
	log(ctx, LevelInfo, msg, args...)
}

func Notice(ctx context.Context, msg any, args ...any) {
	log(ctx, LevelNotice, msg, args...)
}

func Warn(ctx context.Context, msg any, args ...any) {
	log(ctx, LevelWarn, msg, args...)
}

func Error(ctx context.Context, msg any, args ...any) {
	log(ctx, LevelError, msg, args...)
}

// Display prints a message without a time and level: to the program box or log panel
// ctx belongs to, otherwise to the terminal, unless the menus own it. The log file
// doesn't get it.
func Display(ctx context.Context, msg any, args ...any) {
	text, _ := formatMsg(msg, args)
	w := console.GetTUIWriter(ctx)
	for line := range strings.SplitSeq(text, "\n") {
		if w != nil {
			fmt.Fprintln(console.StyledWriter(w), line)
		} else if !TUIMode.Load() {
			console.Println(line + "{{[-]}}")
		}
	}
}

// DisplayTable displays a table: a row of headers, then the cells, row by row.
func DisplayTable(ctx context.Context, headers, cells []string) {
	lineChars := console.LineCharactersFor(console.ConnTypeFromContext(ctx))
	Display(ctx, console.TableLines(headers, cells, lineChars))
}

// Table logs a table at level: a row of headers, then the cells, row by row.
func Table(ctx context.Context, level slog.Level, headers, cells []string) {
	Lines(ctx, level, console.TableLines(headers, cells, true), console.TableLines(headers, cells, false))
}
