//go:build linux

package serve

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"text/template"

	"DockSTARTer2/internal/version"
)

const systemdUnitName = "dockstarter2.service"
const systemdUnitDir = "/etc/systemd/system"

var systemdUnitTemplate = template.Must(template.New("unit").Funcs(template.FuncMap{
	"line": systemdEscape,
	"word": systemdWord,
}).Parse(`[Unit]
Description={{line .Name}} SSH and web server
After=network.target

[Service]
Type=simple
User={{line .Username}}
Group={{line .Group}}
WorkingDirectory={{line .HomeDir}}
{{- range .Env}}
Environment={{word (print .Key "=" .Value)}}
{{- end}}
ExecStart={{word .ExecPath}} --non-interactive --server-daemon{{range .PortArgs}} {{word .}}{{end}}
ExecStop={{word .ExecPath}} --non-interactive --server stop{{with .StopPort}} {{.}}{{end}}
TimeoutStopSec=15
Restart=on-failure
RestartSec=5

[Install]
WantedBy=multi-user.target
`))

type systemdUnitData struct {
	serviceAccount
	Name     string
	ExecPath string
	PortArgs []string // appended after --server-daemon
	StopPort string   // the port that identifies this server, "" to stop every one
}

// systemdEscape returns s for a setting that takes the rest of the line. A %
// starts a specifier.
func systemdEscape(s string) string {
	return strings.ReplaceAll(s, "%", "%%")
}

// systemdWord returns s as one word of a setting that takes several.
func systemdWord(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(systemdEscape(s)) + `"`
}

func systemdUnitPath() string {
	return filepath.Join(systemdUnitDir, systemdUnitName)
}

// unitFile returns the unit file that runs the server from execPath as account.
func unitFile(account serviceAccount, execPath string, sshPort, webPort int) ([]byte, error) {
	data := systemdUnitData{
		serviceAccount: account,
		Name:           version.ApplicationName,
		ExecPath:       execPath,
		PortArgs:       portArgs(sshPort, webPort),
	}
	if sshPort > 0 {
		data.StopPort = strconv.Itoa(sshPort)
	} else if webPort > 0 {
		data.StopPort = strconv.Itoa(webPort)
	}
	var buf bytes.Buffer
	if err := systemdUnitTemplate.Execute(&buf, data); err != nil {
		return nil, fmt.Errorf("rendering unit file: %w", err)
	}
	return buf.Bytes(), nil
}

// InstallService writes the systemd system unit file and reloads the daemon.
// Requires sudo. sshPort/webPort are written into it; -1 leaves one to the
// config file.
func InstallService(ctx context.Context, execPath string, sshPort, webPort int) error {
	account, err := currentAccount()
	if err != nil {
		return err
	}
	unit, err := unitFile(account, execPath, sshPort, webPort)
	if err != nil {
		return err
	}
	if err := installRootFile(ctx, systemdUnitPath(), unit); err != nil {
		return err
	}
	return sudo(ctx, "systemctl", "daemon-reload")
}

// UninstallService stops, disables, and removes the systemd system unit file.
func UninstallService(ctx context.Context) error {
	// It fails for a service that isn't installed or running, which is fine.
	_ = sudo(ctx, "systemctl", "disable", "--now", systemdUnitName)
	if err := sudo(ctx, "rm", "-f", systemdUnitPath()); err != nil {
		return err
	}
	return sudo(ctx, "systemctl", "daemon-reload")
}

// EnableService enables and starts the systemd system unit.
func EnableService(ctx context.Context) error {
	return sudo(ctx, "systemctl", "enable", "--now", systemdUnitName)
}

// DisableService stops and disables the systemd system unit.
func DisableService(ctx context.Context) error {
	return sudo(ctx, "systemctl", "disable", "--now", systemdUnitName)
}

// ServiceInstalled reports whether the systemd unit file exists.
func ServiceInstalled() (bool, error) {
	_, err := os.Stat(systemdUnitPath())
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// ServiceEnabled reports whether the unit starts at boot.
func ServiceEnabled() bool {
	out, _ := exec.Command("systemctl", "is-enabled", systemdUnitName).Output()
	return strings.TrimSpace(string(out)) == "enabled"
}
