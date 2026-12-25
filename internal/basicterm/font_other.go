//go:build !linux

package basicterm

func readFont(uintptr) map[rune]bool { return nil }
