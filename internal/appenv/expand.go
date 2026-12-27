package appenv

import (
	"maps"
	"slices"
	"strings"
)

// ExpandVars recursively expands variables in a string until no more changes occur or a limit is reached.
// It mimics the Bash expand_vars function.
func ExpandVars(s string, vars map[string]string) string {
	changed := true
	loopCount := 0
	maxLoops := 10

	for changed && loopCount < maxLoops {
		changed = false
		for key, val := range vars {
			// Check for ${KEY?} pattern
			pattern1 := "${" + key + "?}"
			if strings.Contains(s, pattern1) {
				newS := strings.ReplaceAll(s, pattern1, val)
				if newS != s {
					s = newS
					changed = true
				}
			}
			// Check for ${KEY} pattern
			pattern2 := "${" + key + "}"
			if strings.Contains(s, pattern2) {
				newS := strings.ReplaceAll(s, pattern2, val)
				if newS != s {
					s = newS
					changed = true
				}
			}
		}
		loopCount++
	}
	return s
}

// ReplaceWithVars returns path with the folder that it starts with written as the one of
// vars that has that value, as "${NAME?}". The longest value that fits is used.
func ReplaceWithVars(path string, vars map[string]string) string {
	best := ""
	for _, name := range slices.Sorted(maps.Keys(vars)) {
		folder := vars[name]
		fits := folder != "" && folder != "/" && (path == folder || strings.HasPrefix(path, folder+"/"))
		if fits && (best == "" || len(folder) > len(vars[best])) {
			best = name
		}
	}
	if best == "" {
		return path
	}
	return "${" + best + "?}" + path[len(vars[best]):]
}
