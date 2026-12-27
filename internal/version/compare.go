package version

import (
	"cmp"
	"strconv"
	"strings"
)

// Compare orders two versions such as "v2.20261225.1" and "v1.2.3-rc.2":
// negative when a is older than b, 0 when they're the same, positive when a
// is newer. Numbers compare as numbers, one that's missing as 0, and a version
// is newer than the same one with a "-suffix".
func Compare(a, b string) int {
	numbersA, suffixA, _ := strings.Cut(strings.TrimPrefix(a, "v"), "-")
	numbersB, suffixB, _ := strings.Cut(strings.TrimPrefix(b, "v"), "-")
	if c := compareParts(numbersA, numbersB, "0"); c != 0 {
		return c
	}
	if suffixA == "" || suffixB == "" {
		return cmp.Compare(len(suffixB), len(suffixA))
	}
	return compareParts(suffixA, suffixB, "")
}

// compareParts compares the dot-separated parts of a and b in turn, with
// missing for each that only one of them has.
func compareParts(a, b, missing string) int {
	partsA, partsB := strings.Split(a, "."), strings.Split(b, ".")
	for i := range max(len(partsA), len(partsB)) {
		partA, partB := missing, missing
		if i < len(partsA) {
			partA = partsA[i]
		}
		if i < len(partsB) {
			partB = partsB[i]
		}
		c := strings.Compare(partA, partB)
		numberA, errA := strconv.Atoi(partA)
		numberB, errB := strconv.Atoi(partB)
		if errA == nil && errB == nil {
			c = cmp.Compare(numberA, numberB)
		}
		if c != 0 {
			return c
		}
	}
	return 0
}
