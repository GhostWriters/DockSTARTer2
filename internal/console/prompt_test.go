package console

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
)

func TestReadAnswer(t *testing.T) {
	for _, tt := range []struct {
		keys          string
		defYes, defNo bool
		want          bool
		err           error
	}{
		{keys: "y", want: true},
		{keys: "xN"},
		{keys: "\r", defYes: true, want: true},
		{keys: "\n", defNo: true},
		{keys: "\r\ry", want: true}, // Enter answers nothing without a default
		{keys: "", defYes: true, want: true},
		{keys: "", defNo: true},
		{keys: ""},
		{keys: "\x03", defYes: true, err: ErrUserAborted},
	} {
		got, err := readAnswer(strings.NewReader(tt.keys), tt.defYes, tt.defNo)
		if got != tt.want || !errors.Is(err, tt.err) {
			t.Errorf("readAnswer(%q, %v, %v) = %v, %v; want %v, %v", tt.keys, tt.defYes, tt.defNo, got, err, tt.want, tt.err)
		}
	}
}

func TestReadLine(t *testing.T) {
	in := strings.NewReader("one\r\ntwo\n\nlast")
	for _, want := range []string{"one", "two", "", "last"} {
		if got, err := readLine(in); got != want || err != nil {
			t.Errorf("readLine = %q, %v; want %q", got, err, want)
		}
	}
	if got, err := readLine(in); got != "" || !errors.Is(err, io.EOF) {
		t.Errorf("readLine at the end = %q, %v; want an error", got, err)
	}
}

// TestQuestionPrompt checks what's asked and printed, with a dialog of the context's.
func TestQuestionPrompt(t *testing.T) {
	var printed []string
	printer := func(_ context.Context, msg any, args ...any) {
		printed = append(printed, fmt.Sprintf(msg.(string), args...))
	}
	var asked string
	ctx := WithConfirmFunc(context.Background(), func(title, question string, defaultYes bool) bool {
		asked = fmt.Sprint(title, "|", question, "|", defaultYes)
		return true
	})
	got, err := QuestionPrompt(ctx, printer, "", "Sure?", "N", false)
	if !got || err != nil || asked != "Confirmation|Sure?|false" {
		t.Errorf("QuestionPrompt = %v, %v, asked %q", got, err, asked)
	}
	if want := []string{"Sure?", "[yN]", "Answered: {{|Yes|}}Yes{{[-]}}"}; !slices.Equal(printed, want) {
		t.Errorf("printed %q, want %q", printed, want)
	}

	asked, printed = "", nil
	if got, err := QuestionPrompt(ctx, printer, "", "Sure?", "N", true); !got || err != nil || asked != "" || printed != nil {
		t.Errorf("with yes: %v, %v, asked %q, printed %q; want the answer without asking", got, err, asked, printed)
	}
}
