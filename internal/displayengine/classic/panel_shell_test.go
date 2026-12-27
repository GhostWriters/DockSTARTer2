package classic

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/paths"
)

func TestCheckProgram(t *testing.T) {
	for _, tt := range []struct {
		program             string
		wantHere, wantThere bool // in DS2's own terminal, and in a session of its server
	}{
		{"ls", true, true},
		{"curl", true, true},
		{"vim", true, false},
		{"bash", true, false},
		{"find", true, false},
		{"/bin/ls", true, false},
		{"/tmp/ls", true, false},
		{"./ls", true, false},
		{"LS", true, false},
		{"sudo", false, false},
		{"/usr/bin/sudo", false, false},
		{"SUDO", false, false},
		{"ds2", false, false},
	} {
		if err := checkProgram(tt.program, false); (err == nil) != tt.wantHere {
			t.Errorf("checkProgram(%q) in DS2's own terminal = %v; want it allowed: %v", tt.program, err, tt.wantHere)
		}
		if err := checkProgram(tt.program, true); (err == nil) != tt.wantThere {
			t.Errorf("checkProgram(%q) in a server session = %v; want it allowed: %v", tt.program, err, tt.wantThere)
		}
	}
}

func TestShellArgvPlainCommandsOnly(t *testing.T) {
	for _, command := range []string{
		"ls; id", "ls && id", "ls | cat", "ls &", "ls > out", "! ls", "A=b ls", "echo $(id)", "echo `id`", "(ls)", "cat <(id)",
	} {
		if argv, err := shellArgv(command, true); err == nil {
			t.Errorf("shellArgv(%q) = %q; want an error", command, argv)
		}
	}
}

func TestShellArgvWords(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("cmd gets the whole command there")
	}
	got, err := shellArgv(`echo "a  b" 'c d' e\ f`, true)
	if want := []string{"echo", "a  b", "c d", "e f"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("shellArgv = %q, %v; want %q", got, err, want)
	}
}

func TestPathsIn(t *testing.T) {
	for arg, want := range map[string]string{
		"plain":          "plain",
		"--file=x/y":     "x/y",
		"-f/etc/shadow":  "/etc/shadow",
		"@secret":        "secret",
		"a=@/etc/shadow": "/etc/shadow",
		"-fx":            "x",
		"-nfx/y":         "/y",
	} {
		found := pathsIn(arg)
		if !slices.Contains(found, want) {
			t.Errorf("pathsIn(%q) = %q; want %q among them", arg, found, want)
		}
	}
}

func TestSensitivePaths(t *testing.T) {
	dir := t.TempDir()
	oldConfig, oldState := paths.ConfigHomeOverride, paths.StateHomeOverride
	paths.ConfigHomeOverride, paths.StateHomeOverride = filepath.Join(dir, "config"), filepath.Join(dir, "state")
	t.Cleanup(func() { paths.ConfigHomeOverride, paths.StateHomeOverride = oldConfig, oldState })
	for _, folder := range []string{filepath.Dir(paths.GetConfigFilePath()), paths.GetLocksDir()} {
		if err := os.MkdirAll(folder, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	key, cert, keys := filepath.Join(dir, "web.key"), filepath.Join(dir, "web.crt"), filepath.Join(dir, "allowed")
	settings := "[server.web]\ntls_key = '" + key + "'\ntls_cert = '" + cert + "'\n[server.auth]\nauth_keys_file = '" + keys + "'\n"
	for file, text := range map[string]string{paths.GetConfigFilePath(): settings, key: "k", cert: "c", keys: "a", filepath.Join(dir, "notes"): "n"} {
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	server := config.LoadAppConfig().Server

	refused := []string{
		paths.GetConfigFilePath(),
		paths.GetConfigFilePath() + config.BrokenSuffix,
		filepath.Join(dir, "config", ".", "x", "..", filepath.Base(filepath.Dir(paths.GetConfigFilePath())), filepath.Base(paths.GetConfigFilePath())),
		"--file=" + paths.GetConfigFilePath(),
		"@" + paths.GetConfigFilePath(),
		key,
		keys,
		server.HostKeyPath(),
		paths.GetLocksDir(),
		filepath.Join(paths.GetLocksDir(), "edit.lock"),
		filepath.Join(paths.GetStateDir(), "stop.123.request"),
		"file:///etc/shadow",
		"FILE://localhost/etc/shado%77",
		filepath.Join(dir, ".ssh"),
		filepath.Join(dir, ".ssh", "id_ed25519"),
	}
	if runtime.GOOS != "windows" {
		refused = append(refused, "/etc/shadow", "/etc/gshadow", "-f/etc/shadow")
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(key, link); err == nil { // Windows may not allow it
		refused = append(refused, link)
	}
	hard := filepath.Join(dir, "hard")
	if err := os.Link(paths.GetConfigFilePath(), hard); err == nil {
		refused = append(refused, hard)
	}
	for _, arg := range refused {
		if got := findSensitivePathArg([]string{"cat", "-n", arg}); got != arg {
			t.Errorf("%q isn't refused", arg)
		}
	}
	if got := findSensitivePathArg([]string{"cat", "-n", filepath.Join(dir, "notes"), dir, filepath.Join(paths.GetStateDir(), "stop.txt"), "a.ssh"}); got != "" {
		t.Errorf("%q is refused", got)
	}
}

func TestShellTaskSystemConsoleOnly(t *testing.T) {
	m := &PanelModel{PanelMode: "log", connType: "local"}
	if _, err := m.shellTask("ls", false); err == nil || !strings.Contains(err.Error(), "System Console") {
		t.Errorf("in the DS2 console: %v; want it refused", err)
	}
	m.PanelMode = "system"
	if _, err := m.shellTask("", false); err == nil {
		t.Error("an empty command isn't refused")
	}
	if task, err := m.shellTask("ls", false); task == nil || err != nil {
		t.Errorf("ls: %v; want a task", err)
	}
	m.connType = "web"
	if _, err := m.shellTask("vim", true); err == nil {
		t.Error("vim isn't refused in a server session")
	}
}
