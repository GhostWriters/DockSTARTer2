//go:build darwin

package serve

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"text/template"
)

const launchDaemonLabel = "com.dockstarter2.server"
const launchDaemonDir = "/Library/LaunchDaemons"

var launchDaemonTemplate = template.Must(template.New("plist").Funcs(template.FuncMap{
	"xml": xmlText,
}).Parse(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>{{xml .Label}}</string>
	<key>UserName</key>
	<string>{{xml .Username}}</string>
	<key>GroupName</key>
	<string>{{xml .Group}}</string>
	<key>WorkingDirectory</key>
	<string>{{xml .HomeDir}}</string>
	<key>EnvironmentVariables</key>
	<dict>
		{{- range .Env}}
		<key>{{xml .Key}}</key>
		<string>{{xml .Value}}</string>
		{{- end}}
	</dict>
	<key>ProgramArguments</key>
	<array>
		<string>{{xml .ExecPath}}</string>
		<string>--non-interactive</string>
		<string>--server-daemon</string>
		{{- range .PortArgs}}
		<string>{{xml .}}</string>
		{{- end}}
	</array>
	<key>RunAtLoad</key>
	<true/>
	<key>KeepAlive</key>
	<false/>
</dict>
</plist>
`))

type launchDaemonData struct {
	serviceAccount
	Label    string
	ExecPath string
	PortArgs []string // appended after --server-daemon
}

// xmlText escapes s for the text of an XML element.
func xmlText(s string) (string, error) {
	var buf bytes.Buffer
	err := xml.EscapeText(&buf, []byte(s))
	return buf.String(), err
}

func launchDaemonPath() string {
	return filepath.Join(launchDaemonDir, launchDaemonLabel+".plist")
}

// InstallService writes the launchd system daemon plist file.
// Requires sudo. sshPort/webPort are written into it; -1 leaves one to the
// config file.
func InstallService(ctx context.Context, execPath string, sshPort, webPort int) error {
	account, err := currentAccount()
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := launchDaemonTemplate.Execute(&buf, launchDaemonData{
		serviceAccount: account,
		Label:          launchDaemonLabel,
		ExecPath:       execPath,
		PortArgs:       portArgs(sshPort, webPort),
	}); err != nil {
		return fmt.Errorf("rendering plist: %w", err)
	}
	if err := sudo(ctx, "mkdir", "-p", launchDaemonDir); err != nil {
		return err
	}
	return installRootFile(ctx, launchDaemonPath(), buf.Bytes())
}

// UninstallService unloads and removes the launchd daemon plist file.
func UninstallService(ctx context.Context) error {
	// It fails for a service that isn't installed or loaded, which is fine.
	_ = sudo(ctx, "launchctl", "unload", launchDaemonPath())
	return sudo(ctx, "rm", "-f", launchDaemonPath())
}

// EnableService loads the launchd daemon, now and at boot (-w).
func EnableService(ctx context.Context) error {
	return sudo(ctx, "launchctl", "load", "-w", launchDaemonPath())
}

// DisableService unloads the launchd daemon, now and at boot (-w).
func DisableService(ctx context.Context) error {
	return sudo(ctx, "launchctl", "unload", "-w", launchDaemonPath())
}

// ServiceInstalled reports whether the launchd plist file exists.
func ServiceInstalled() (bool, error) {
	_, err := os.Stat(launchDaemonPath())
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// ServiceEnabled reports whether the launchd daemon is loaded.
func ServiceEnabled() bool {
	return exec.Command("launchctl", "print", "system/"+launchDaemonLabel).Run() == nil
}
