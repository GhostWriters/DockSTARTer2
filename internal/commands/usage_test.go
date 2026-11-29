package commands

import (
	"strings"
	"testing"

	"github.com/GhostWriters/semstyle"
)

// usageRows returns target's usage as plain rows.
func usageRows(target string) []string {
	return strings.Split(strings.TrimRight(semstyle.ToPlain(GetUsage(target, true)), "\n"), "\n")
}

func TestUsageDescriptionsWrapAsParagraphs(t *testing.T) {
	// Every wrapped description row fits the width.
	for _, row := range usageRows("") {
		if len(row) > 1 && row[0] == '\t' && row[1] != ' ' && len(row)-1 > usageParagraphWidth {
			t.Errorf("row wider than %d: %q", usageParagraphWidth, row)
		}
	}

	// A sentence split over source lines flows as one paragraph: only its last
	// row may be short.
	var status []string
	for _, row := range usageRows("-c") {
		if strings.HasPrefix(row, "\tShow the state") || len(status) > 0 && strings.HasPrefix(row, "\t") {
			status = append(status, row)
		} else if len(status) > 0 {
			break
		}
	}
	if len(status) < 2 {
		t.Fatalf("status description = %q, want several rows", status)
	}
	for _, row := range status[:len(status)-1] {
		if len(row)-1 < usageParagraphWidth-15 {
			t.Errorf("status row %q is short: the paragraph didn't flow", row)
		}
	}

	// A line starting with a capital or a tag starts a new point.
	rows := strings.Join(usageRows("--app-template-extract"), "\n")
	for _, start := range []string{"\tA user copy takes precedence", "\tFails if the destination"} {
		if !strings.Contains(rows, "\n"+start) {
			t.Errorf("--app-template-extract: want a row starting %q in\n%s", start, rows)
		}
	}
	rows = strings.Join(usageRows("--tint"), "\n")
	for _, start := range []string{"\tuser:<name> --", "\tembedded:<name> --", "\tfile:<path> --"} {
		if !strings.Contains(rows, "\n"+start) {
			t.Errorf("--tint: want list item row starting %q in\n%s", start, rows)
		}
	}
}
