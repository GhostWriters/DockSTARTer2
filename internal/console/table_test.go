package console

import (
	"slices"
	"testing"

	"github.com/GhostWriters/semstyle"
)

func TestTableLines(t *testing.T) {
	headers := []string{"Name", "日本"}
	cells := []string{"{{|App|}}Plex{{[-]}}", "two\nlines", Literal("{{|x|}}")}
	for _, tt := range []struct {
		lineChars bool
		want      []string
	}{
		{true, []string{
			"┌─────────┬───────────┐",
			"│ Name    │ 日本      │",
			"├─────────┼───────────┤",
			"│ Plex    │ two lines │",
			"│ {{|x|}} │           │",
			"└─────────┴───────────┘",
		}},
		{false, []string{
			"+---------------------+",
			"| Name    | 日本      |",
			"|---------+-----------|",
			"| Plex    | two lines |",
			"| {{|x|}} |           |",
			"+---------------------+",
		}},
	} {
		var got []string
		for _, line := range TableLines(headers, cells, tt.lineChars) {
			got = append(got, Unliteral(semstyle.ToPlain(line)))
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("TableLines(lineChars %v):\ngot  %q\nwant %q", tt.lineChars, got, tt.want)
		}
	}
	if got := TableLines(nil, cells, true); got != nil {
		t.Errorf("TableLines without headers = %q", got)
	}
}
