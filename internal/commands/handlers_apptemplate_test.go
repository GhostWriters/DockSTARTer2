package commands

import (
	"context"
	"testing"
)

// The refusals happen before any file is read, so no templates folder is needed.
func TestHandleAppTemplateExtractRefuses(t *testing.T) {
	tests := []struct {
		arg     string
		wantErr string
	}{
		{".TEMPLATE", ".TEMPLATE can't be extracted"},
		{".template", ".TEMPLATE can't be extracted"},
		{"radarr__4k", "invalid app name: radarr__4k"},
		{"bad-name", "invalid app name: bad-name"},
		{"4radarr", "invalid app name: 4radarr"},
	}
	for _, tt := range tests {
		t.Run(tt.arg, func(t *testing.T) {
			err := HandleAppTemplateExtract(context.Background(), &CommandGroup{
				Command: "--app-template-extract",
				Args:    []string{tt.arg},
			})
			if err == nil || err.Error() != tt.wantErr {
				t.Errorf("HandleAppTemplateExtract(%q) error = %v, want %q", tt.arg, err, tt.wantErr)
			}
		})
	}
}

func TestHandleAppTemplateNewRefuses(t *testing.T) {
	for _, arg := range []string{"radarr__4k", "bad-name", "4radarr"} {
		t.Run(arg, func(t *testing.T) {
			err := HandleAppTemplateNew(context.Background(), &CommandGroup{
				Command: "--app-template-new",
				Args:    []string{arg},
			})
			if want := "invalid app name: " + arg; err == nil || err.Error() != want {
				t.Errorf("HandleAppTemplateNew(%q) error = %v, want %q", arg, err, want)
			}
		})
	}
}
