package console

import (
	"os/exec"
	"runtime"
)

// OpenURL opens url in the default browser of the machine DS2 runs on.
func OpenURL(url string) error {
	name, args := "xdg-open", []string{url}
	switch runtime.GOOS {
	case "windows":
		// "start" is a command of cmd.exe only.
		name, args = "rundll32", []string{"url.dll,FileProtocolHandler", url}
	case "darwin":
		name = "open"
	}
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	// It can run for as long as the browser does.
	go func() { _ = cmd.Wait() }()
	return nil
}
