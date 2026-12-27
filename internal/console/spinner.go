package console

import (
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	"charm.land/lipgloss/v2"
	semstyle "github.com/GhostWriters/semstyle/lg"
)

var (
	// SpinnerColor is the ANSI color used for spinner frames in both CLI and TUI contexts.
	SpinnerColor = lipgloss.Color("2") // green

	SpinnerFramesASCII        = []string{"|", "/", "-", "\\"}
	SpinnerFramesTitleASCII   = []string{"|", "/", "-", "\\"}
	SpinnerFramesUnicode      = []string{"⣷", "⣯", "⣟", "⡿", "⢿", "⣻", "⣽", "⣾"}
	SpinnerFramesTitleUnicode = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	cliSpinnerStyle           = lipgloss.NewStyle().Foreground(SpinnerColor)
)

// termMu keeps the writers to the terminal, the spinner among them, from mixing their
// output. It also guards spinner.
var termMu sync.Mutex

// spinner is the terminal's.
var spinner struct {
	users  int           // the StartSpinner calls not stopped
	done   chan struct{} // closed by the last one's stop
	paused bool
	frame  int
	shown  bool // a frame is on the current line
	inLine bool // SpinnerSafeWriter's output stands in the middle of a line
}

// TitleSpinnerFrames returns the left (clockwise) and right (counter-clockwise) frame
// characters for the current spinner position, using the title spinner frame set.
// The right frame mirrors the left so both appear to spin toward the center.
func TitleSpinnerFrames(frame int, lineCharacters bool) (left, right string) {
	if lineCharacters {
		frames := SpinnerFramesTitleUnicode
		n := len(frames)
		left = frames[frame%n]
		right = frames[(n-frame%n)%n]
	} else {
		frames := SpinnerFramesTitleASCII
		n := len(frames)
		left = frames[frame%n]
		right = frames[(n-frame%n)%n]
	}
	return
}

// tallSpinnerGap is how many of the ring's dots the tall spinner leaves
// unlit, as the title spinner does of its 6: one fewer while the head
// waits at a corner for the tail.
const tallSpinnerGap = 3

// SpinnerFrameCycle is a multiple of every title spinner's frame count, for
// a frame counter that wraps without jumping any of them.
const SpinnerFrameCycle = 140

// tallSpinners holds the tall spinner's frames by cell count.
var tallSpinners sync.Map

// TallSpinnerFrames returns the title spinner cells braille cells tall: a
// trail going clockwise round the edge of the stacked cells, top cell first.
// As in the title spinner, the head turns each corner a frame before the
// tail follows.
func TallSpinnerFrames(cells int) [][]string {
	if f, ok := tallSpinners.Load(cells); ok {
		return f.([][]string)
	}
	f, _ := tallSpinners.LoadOrStore(cells, tallSpinnerFrames(cells))
	return f.([][]string)
}

func tallSpinnerFrames(cells int) [][]string {
	// Braille dot bits by column and row within a cell.
	bits := [2][4]rune{{0x01, 0x02, 0x04, 0x40}, {0x08, 0x10, 0x20, 0x80}}
	type dot struct{ x, y int }
	h := cells * 4
	ring := []dot{{0, 0}, {1, 0}}
	for y := 1; y < h; y++ {
		ring = append(ring, dot{1, y})
	}
	ring = append(ring, dot{0, h - 1})
	for y := h - 2; y > 0; y-- {
		ring = append(ring, dot{0, y})
	}
	trail := len(ring) - tallSpinnerGap
	frame := func(head, n int) []string {
		lit := make([]rune, cells)
		for i := range n {
			d := ring[(head-i+len(ring))%len(ring)]
			lit[d.y/4] |= bits[d.x][d.y%4]
		}
		f := make([]string, cells)
		for c, l := range lit {
			f[c] = string(0x2800 + l)
		}
		return f
	}
	var frames [][]string
	for head, d := range ring {
		// The top and bottom rows' dots are the corners: two dots wide.
		if d.y == 0 || d.y == h-1 {
			frames = append(frames, frame(head, trail+1))
		}
		frames = append(frames, frame(head, trail))
	}
	return frames
}

// TallTitleSpinnerFrames returns the cells-tall title spinner's left
// (clockwise) and right columns, top cell first. The right is the left
// mirrored, so the two trails move together.
func TallTitleSpinnerFrames(frame, cells int) (left, right []string) {
	frames := TallSpinnerFrames(cells)
	left = frames[frame%len(frames)]
	right = make([]string, len(left))
	for i, c := range left {
		right[i] = mirrorBraille(c)
	}
	return left, right
}

// mirrorBraille returns braille cell c flipped left to right.
func mirrorBraille(c string) string {
	r := []rune(c)
	if len(r) != 1 || r[0] < 0x2800 || r[0] > 0x28FF {
		return c
	}
	d := r[0] - 0x2800
	// Each row's left dot bit and its right dot bit.
	pairs := [4][2]rune{{0x01, 0x08}, {0x02, 0x10}, {0x04, 0x20}, {0x40, 0x80}}
	var m rune
	for _, p := range pairs {
		if d&p[0] != 0 {
			m |= p[1]
		}
		if d&p[1] != 0 {
			m |= p[0]
		}
	}
	return string(0x2800 + m)
}

// AdvanceTitleSpinnerFrame returns the next spinner frame index and whether
// enough time has elapsed to advance, given the current frame, last-advance
// timestamp, current time, and whether line-drawing characters are enabled.
// Callers gate this on their own "is a spinner active" condition; this only
// computes the shared cadence/frame-set math for title-style spinners
// (MenuModel, TabbedVarsEditorModel, PanelModel).
func AdvanceTitleSpinnerFrame(frame int, lastSpinner, now time.Time, lineCharacters bool) (newFrame int, newLastSpinner time.Time, advanced bool) {
	if !SpinnerEnabled() {
		return frame, lastSpinner, false
	}
	fps := time.Duration(SpinnerSpeed()) * time.Millisecond
	if fps <= 0 || now.Sub(lastSpinner) < fps {
		return frame, lastSpinner, false
	}
	frames := SpinnerFramesTitleUnicode
	if !lineCharacters {
		frames = SpinnerFramesTitleASCII
	}
	return (frame + 1) % len(frames), now, true
}

// LockTerminal takes the terminal for writing. The caller clears the spinner's line
// (ClearSpinnerLine) before its output and draws it again after (ShowSpinnerFrame).
func LockTerminal() { termMu.Lock() }

// UnlockTerminal gives the terminal back.
func UnlockTerminal() { termMu.Unlock() }

// ClearSpinnerLine takes the spinner off its line. The caller holds the terminal.
func ClearSpinnerLine() {
	if spinner.shown {
		fmt.Fprint(os.Stderr, "\r\033[K\033[?25h")
		spinner.shown = false
	}
}

// ShowSpinnerFrame draws the spinner if it runs. The caller holds the terminal, its
// cursor at the start of an empty line.
func ShowSpinnerFrame() {
	if spinner.users == 0 || spinner.paused || spinner.inLine || IsTUIEnabled() || GlobalViewport.IsActive() {
		return
	}
	frames := SpinnerFramesASCII
	if LineCharacters() {
		frames = SpinnerFramesUnicode
	}
	fmt.Fprint(os.Stderr, "\033[?25l\r"+cliSpinnerStyle.Render(frames[spinner.frame%len(frames)]))
	spinner.shown = true
}

// StartSpinner shows the spinner until stop is called, if the terminal and the settings
// have it.
func StartSpinner() (stop func()) {
	if !IsTTY() || IsTUIEnabled() || !SpinnerEnabled() {
		return func() {}
	}
	LockTerminal()
	defer UnlockTerminal()
	spinner.users++
	if spinner.users == 1 {
		spinner.paused, spinner.frame, spinner.done = false, 0, make(chan struct{})
		go runSpinner(spinner.done, time.Duration(max(SpinnerSpeed(), 1))*time.Millisecond)
	}
	return sync.OnceFunc(func() {
		LockTerminal()
		defer UnlockTerminal()
		spinner.users--
		if spinner.users == 0 {
			close(spinner.done)
			ClearSpinnerLine()
			spinner.inLine = false
		}
	})
}

// runSpinner moves the spinner on at each interval until done.
func runSpinner(done <-chan struct{}, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			LockTerminal()
			spinner.frame++
			ShowSpinnerFrame()
			UnlockTerminal()
		}
	}
}

// PauseSpinner hides the spinner until ResumeSpinner, for a question or output that
// can't share the terminal with it.
func PauseSpinner() {
	LockTerminal()
	defer UnlockTerminal()
	spinner.paused = true
	ClearSpinnerLine()
}

// ResumeSpinner shows the spinner again after PauseSpinner.
func ResumeSpinner() {
	LockTerminal()
	defer UnlockTerminal()
	spinner.paused = false
}

// RestoreCursor shows the terminal's cursor, which the spinner hides.
func RestoreCursor() {
	if IsTTY() {
		fmt.Fprint(os.Stderr, "\033[?25h")
	}
}

// Println prints a line of styled text: in the viewport while it's open, otherwise on
// stdout.
func Println(line string) {
	text := ForTerminal(semstyle.ToANSI(line))
	if GlobalViewport.add([]string{text}) {
		return
	}
	LockTerminal()
	defer UnlockTerminal()
	ClearSpinnerLine()
	fmt.Println(text)
	ShowSpinnerFrame()
}

// spinnerSafeWriter is SpinnerSafeWriter's.
type spinnerSafeWriter struct{ w io.Writer }

func (s spinnerSafeWriter) Write(p []byte) (int, error) {
	LockTerminal()
	defer UnlockTerminal()
	ClearSpinnerLine()
	n, err := s.w.Write(p)
	if n > 0 {
		spinner.inLine = p[n-1] != '\n'
	}
	ShowSpinnerFrame()
	return n, err
}

// SpinnerSafeWriter returns a writer to w, standard output or error, that keeps the
// spinner out of what's written.
func SpinnerSafeWriter(w io.Writer) io.Writer { return spinnerSafeWriter{w} }
