//go:build linux

package basicterm

import (
	"unsafe"

	"golang.org/x/sys/unix"
)

// gioUnimap is the request for the characters in a console's font.
const gioUnimap = 0x4b66

// readFont returns the characters in the font of the console that fd is, or
// nil if it isn't one of this machine.
func readFont(fd uintptr) map[rune]bool {
	// A character, and which of the font's pictures it has.
	type pair [2]uint16
	pairs := make([]pair, 1<<16-1)
	list := struct {
		count uint16
		pairs *pair
	}{uint16(len(pairs)), &pairs[0]}
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, fd, gioUnimap, uintptr(unsafe.Pointer(&list))); errno != 0 || list.count == 0 {
		return nil
	}
	font := make(map[rune]bool, list.count)
	for _, p := range pairs[:list.count] {
		font[rune(p[0])] = true
	}
	return font
}
