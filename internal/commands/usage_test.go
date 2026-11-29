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
	// Every description row, hand-aligned ones too, fits the width.
	for _, row := range usageRows("") {
		if len(row) > 1 && row[0] == '\t' && len(row)-1 > usageParagraphWidth {
			t.Errorf("row wider than %d: %q", usageParagraphWidth, row)
		}
	}

	// A long hand-aligned line wraps at its own indent.
	slot := usageRows("--ansi-override")
	for i, row := range slot {
		if strings.HasPrefix(row, "\t  <slot>:") {
			if i+1 >= len(slot) || !strings.HasPrefix(slot[i+1], "\t  ") || slot[i+1][3] == ' ' {
				t.Errorf("--ansi-override <slot> line didn't wrap at its indent: %q", slot[i:])
			}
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
