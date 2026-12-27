package console

import (
	"math/bits"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestStartSpinner checks that the spinner runs until the last of its users stops it,
// and leaves its line empty and the cursor shown.
func TestStartSpinner(t *testing.T) {
	stderr, tty, display := os.Stderr, IsTTY, DisplayFor("local")
	defer func() {
		os.Stderr, IsTTY = stderr, tty
		SetConnTypeDisplay("local", display)
	}()
	file, err := os.Create(filepath.Join(t.TempDir(), "stderr"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	os.Stderr, IsTTY = file, func() bool { return true }
	SetConnTypeDisplay("local", ConnTypeDisplay{Spinner: true, SpinnerSpeed: 1, RefreshRate: 1})
	output := func() string {
		LockTerminal()
		defer UnlockTerminal()
		data, err := os.ReadFile(file.Name())
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	drawsAfter := func(before string) bool {
		for range 200 {
			if len(output()) > len(before) {
				return true
			}
			time.Sleep(5 * time.Millisecond)
		}
		return false
	}

	stopOuter, stopInner := StartSpinner(), StartSpinner()
	stopInner()
	stopInner()
	if !drawsAfter(output()) {
		t.Error("the spinner stopped with one user left")
	}

	// Output that ends in the middle of a line keeps the spinner off it.
	if _, err := SpinnerSafeWriter(file).Write([]byte("half")); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	if got := output(); !strings.HasSuffix(got, "half") {
		t.Errorf("%q drawn into a line that isn't finished", got[strings.LastIndex(got, "half"):])
	}
	if _, err := SpinnerSafeWriter(file).Write([]byte(" line\n")); err != nil {
		t.Fatal(err)
	}
	if !drawsAfter(output()) {
		t.Error("the spinner isn't drawn after a finished line")
	}

	stopOuter()
	stopped := output()
	if !strings.HasSuffix(stopped, "\r\033[K\033[?25h") {
		t.Errorf("stopped with %q; want the line cleared and the cursor shown", stopped[max(len(stopped)-20, 0):])
	}
	time.Sleep(20 * time.Millisecond)
	if output() != stopped {
		t.Error("the spinner is drawn after it was stopped")
	}
}

// dots returns a tall frame's dots, one bit per braille dot, top cell low.
func dots(f []string) uint64 {
	var d uint64
	for i, c := range f {
		d |= uint64([]rune(c)[0]-0x2800) << (8 * i)
	}
	return d
}

// TestTallSpinnerFrames checks each frame of the tall spinners lights all
// but the title spinner's gap of dots, one more as the head turns each of
// the 4 corners, no cell goes blank, and each next frame moves the head or
// the tail a dot, or both. The right side is the left mirrored.
func TestTallSpinnerFrames(t *testing.T) {
	for cells, trail := range map[int]int{2: 13, 3: 21} {
		frames := TallSpinnerFrames(cells)
		if len(frames) != 8*cells+4 {
			t.Fatalf("%d cells: %d frames; want %d, one per dot round the edge and one per corner", cells, len(frames), 8*cells+4)
		}
		corners := 0
		if SpinnerFrameCycle%len(frames) != 0 {
			t.Errorf("SpinnerFrameCycle %d isn't a multiple of %d", SpinnerFrameCycle, len(frames))
		}
		for i, f := range frames {
			d := dots(f)
			switch n := bits.OnesCount64(d); n {
			case trail + 1:
				corners++
			case trail:
			default:
				t.Errorf("%d cells frame %d %q: %d dots; want %d, or %d at a corner", cells, i, f, n, trail, trail+1)
			}
			for c := range cells {
				if d>>(8*c)&0xFF == 0 {
					t.Errorf("%d cells frame %d %q: cell %d blank", cells, i, f, c)
				}
			}
			next := dots(frames[(i+1)%len(frames)])
			if off, on := bits.OnesCount64(d&^next), bits.OnesCount64(next&^d); off > 1 || on > 1 || off+on == 0 {
				t.Errorf("%d cells frame %d %q to %q: %d dots off, %d on; want at most one each", cells, i, f, frames[(i+1)%len(frames)], off, on)
			}
			l, r := TallTitleSpinnerFrames(i, cells)
			for row := range cells {
				ld, rd := []rune(l[row])[0]-0x2800, []rune(r[row])[0]-0x2800
				// Swapping the columns' bits (0x07<->0x38, 0x40<->0x80) mirrors a cell.
				want := (ld&0x07)<<3 | (ld&0x38)>>3 | (ld&0x40)<<1 | (ld&0x80)>>1
				if l[row] != f[row] || rd != want {
					t.Errorf("%d cells frame %d row %d: %q %q; want the right the left mirrored", cells, i, row, l[row], r[row])
				}
			}
		}
		if corners != 4 {
			t.Errorf("%d cells: %d frames with the head at a corner; want 4", cells, corners)
		}
	}
	for _, frames := range [][]string{SpinnerFramesTitleUnicode, SpinnerFramesTitleASCII} {
		if SpinnerFrameCycle%len(frames) != 0 {
			t.Errorf("SpinnerFrameCycle %d isn't a multiple of %d", SpinnerFrameCycle, len(frames))
		}
	}
}
