package console

import (
	"cmp"
	"context"
	"errors"
	"io"
	"os"
	"strings"

	"golang.org/x/term"
)

// ErrUserAborted is returned for a question answered with Ctrl+C.
var ErrUserAborted = errors.New("user aborted")

// AbortHandler is called for a question on the terminal answered with Ctrl+C.
var AbortHandler func(ctx context.Context)

// Printer prints a question and its answer; logger.Notice is one.
type Printer func(ctx context.Context, msg any, args ...any)

// ConfirmFunc asks a yes or no question in a dialog.
type ConfirmFunc func(title, question string, defaultYes bool) bool

// PromptFunc asks for text in a dialog.
type PromptFunc func(title, question string, sensitive bool, value PromptValue) (string, error)

// PromptValue is a text prompt's values: Initial fills the box; Saved,
// when set, is the setting's saved value, shown beside the box and marked
// while the typed text differs from it.
type PromptValue struct {
	Initial, Saved string
}

// TUIConfirm and TUIPrompt ask in the menus, while they run, for work whose context
// isn't a session's (see WithConfirmFunc and WithPromptFunc).
var (
	TUIConfirm ConfirmFunc
	TUIPrompt  PromptFunc
)

// QuestionPrompt asks a yes or no question and reports whether the answer is yes. def is
// the answer Enter gives, "Y" or "N", or "" if one has to be typed. With yes, as with
// the -y flag, it isn't asked: the answer is yes.
func QuestionPrompt(ctx context.Context, printer Printer, title, question, def string, yes bool) (bool, error) {
	if yes || AssumeYesFor(ctx) {
		return true, nil
	}
	defYes, defNo := strings.EqualFold(def, "y"), strings.EqualFold(def, "n")
	printer(ctx, "%s", question)
	switch {
	case defYes:
		printer(ctx, "[Yn]")
	case defNo:
		printer(ctx, "[yN]")
	default:
		printer(ctx, "[YN]")
	}

	confirm := ConfirmFuncFromContext(ctx)
	if confirm == nil {
		confirm = TUIConfirm
	}
	var answer bool
	if confirm != nil {
		answer = confirm(cmp.Or(title, "Confirmation"), question, defYes)
	} else {
		var err error
		if answer, err = askTerminal(defYes, defNo); err != nil {
			if AbortHandler != nil {
				AbortHandler(ctx)
			}
			return false, err
		}
	}
	if answer {
		printer(ctx, "Answered: {{|Yes|}}Yes{{[-]}}")
	} else {
		printer(ctx, "Answered: {{|No|}}No{{[-]}}")
	}
	return answer, nil
}

// askTerminal reads the key that answers a yes or no question from the terminal.
func askTerminal(defYes, defNo bool) (bool, error) {
	// The view reads the keys while it's open.
	GlobalViewport.Deactivate()
	if fd := int(os.Stdin.Fd()); term.IsTerminal(fd) {
		if state, err := term.MakeRaw(fd); err == nil {
			defer func() { _ = term.Restore(fd, state) }()
		}
	}
	return readAnswer(os.Stdin, defYes, defNo)
}

// readAnswer reads the key that answers a yes or no question from in. At its end the
// answer is that of Enter, or no.
func readAnswer(in io.Reader, defYes, defNo bool) (bool, error) {
	key := make([]byte, 1)
	for {
		if _, err := io.ReadFull(in, key); err != nil {
			return defYes, nil
		}
		switch key[0] {
		case 0x03: // Ctrl+C
			return false, ErrUserAborted
		case 'y', 'Y':
			return true, nil
		case 'n', 'N':
			return false, nil
		case '\r', '\n':
			if defYes || defNo {
				return defYes, nil
			}
		}
	}
}

// TextPrompt asks for a line of text, which isn't shown as it's typed if it's
// sensitive.
func TextPrompt(ctx context.Context, printer Printer, title, question string, sensitive bool, value PromptValue) (string, error) {
	title = cmp.Or(title, "Input Required")
	printer(ctx, "%s", title)
	printer(ctx, "%s:", question)

	prompt := PromptFuncFromContext(ctx)
	if prompt == nil {
		prompt = TUIPrompt
	}
	if prompt != nil {
		return prompt(title, question, sensitive, value)
	}

	GlobalViewport.Deactivate()
	PauseSpinner()
	defer ResumeSpinner()
	if sensitive {
		text, err := term.ReadPassword(int(os.Stdin.Fd()))
		printer(ctx, "") // ends the line the password was typed on
		return string(text), err
	}
	return readLine(os.Stdin)
}

// readLine reads a line from in and nothing after it, which can be the answer to the
// next question.
func readLine(in io.Reader) (string, error) {
	var line []byte
	b := make([]byte, 1)
	for {
		if _, err := io.ReadFull(in, b); err != nil {
			if errors.Is(err, io.EOF) && len(line) > 0 {
				err = nil
			}
			return strings.TrimSpace(string(line)), err
		}
		if b[0] == '\n' {
			return strings.TrimSpace(string(line)), nil
		}
		line = append(line, b[0])
	}
}
