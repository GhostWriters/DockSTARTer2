//go:build linux

package serve

import (
	"strings"
	"testing"
)

func TestUnitFile(t *testing.T) {
	account := serviceAccount{
		Username: "me", Group: "my group", HomeDir: "/home/50% off",
		Env: []envVar{{"HOME", "/home/50% off"}, {"PATH", `/usr/bin:/mnt/c/Program Files/"x"\y`}},
	}
	for _, tt := range []struct {
		name     string
		ssh, web int
		want     []string
	}{
		{"both ports", 40022, 40080, []string{
			"User=me\nGroup=my group\nWorkingDirectory=/home/50%% off\n",
			"\nEnvironment=\"HOME=/home/50%% off\"\n",
			"\nEnvironment=\"PATH=/usr/bin:/mnt/c/Program Files/\\\"x\\\"\\\\y\"\n",
			"\nExecStart=\"/opt/my tools/ds2\" --non-interactive --server-daemon \"40022\" \"40080\"\n",
			"\nExecStop=\"/opt/my tools/ds2\" --non-interactive --server stop 40022\n",
		}},
		{"only a web port", -1, 40080, []string{
			" --server-daemon \"\" \"40080\"\n",
			" --server stop 40080\n",
		}},
		{"the config's ports", -1, -1, []string{
			" --server-daemon\n",
			" --server stop\n",
		}},
	} {
		unit, err := unitFile(account, "/opt/my tools/ds2", tt.ssh, tt.web)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range tt.want {
			if !strings.Contains(string(unit), want) {
				t.Errorf("%s: %q is missing in:\n%s", tt.name, want, unit)
			}
		}
	}
}
