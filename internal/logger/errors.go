package logger

import (
	"context"
	"errors"
	"fmt"

	"DockSTARTer2/internal/console"
)

// ErrReported matches, through errors.Is, every error that Reported marked.
var ErrReported = errors.New("already reported")

// reportedError is an error that was logged.
type reportedError struct{ error }

func (e reportedError) Unwrap() error        { return e.error }
func (e reportedError) Is(target error) bool { return target == ErrReported }

// Reported marks err as logged, so no caller logs it again (see Report). It
// still reads as err.
func Reported(err error) error {
	if err == nil {
		return nil
	}
	return reportedError{err}
}

// Report logs err, unless it was logged already or only says that the user
// chose not to go on, and returns it marked as logged.
func Report(ctx context.Context, err error) error {
	if err == nil || errors.Is(err, ErrReported) || errors.Is(err, console.ErrUserAborted) {
		return err
	}
	Error(ctx, "%v", err)
	return Reported(err)
}

// styled is what an error implements to say that its text has style tags in it.
type styled interface{ StyledText() }

type styledError struct{ error }

func (e styledError) Unwrap() error { return e.error }
func (styledError) StyledText()     {}

// Errorf is fmt.Errorf for an error whose text is written with style tags.
func Errorf(format string, args ...any) error {
	return styledError{fmt.Errorf(format, args...)}
}

// ErrorText returns err's text to put inside styled text. Only that of a styled
// error, such as Errorf makes, has tags in it: any other is shown as it is.
func ErrorText(err error) string {
	text := fmt.Sprint(err)
	var tagged styled
	if errors.As(err, &tagged) {
		return text
	}
	return console.Literal(text)
}
