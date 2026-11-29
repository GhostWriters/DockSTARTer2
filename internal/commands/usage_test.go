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

	// A paragraph flows evenly: only its last row may be short.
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

	// Separate strings stay separate: each list item starts its own row.
	rows := strings.Join(usageRows("--tint"), "\n")
	for _, start := range []string{"\tuser:<name> --", "\tembedded:<name> --", "\tfile:<path> --"} {
		if !strings.Contains(rows, "\n"+start) {
			t.Errorf("--tint: want list item row starting %q in\n%s", start, rows)
		}
	}
}
