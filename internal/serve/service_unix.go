//go:build linux || darwin

package serve

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/user"
	"strconv"
	"strings"

	"github.com/adrg/xdg"

	dsexec "DockSTARTer2/internal/exec"
)

// envVar is an environment variable set for the service.
type envVar struct{ Key, Value string }

// serviceAccount is the user the service runs as: the one installing it, with
// the environment the server needs to find their files.
type serviceAccount struct {
	Username string
	Group    string
	HomeDir  string
	Env      []envVar
}

func currentAccount() (serviceAccount, error) {
	u, err := user.Current()
	if err != nil {
		return serviceAccount{}, fmt.Errorf("getting current user: %w", err)
	}
	a := serviceAccount{
		Username: u.Username,
		Group:    u.Gid,
		HomeDir:  u.HomeDir,
		Env: []envVar{
			{"HOME", u.HomeDir},
			{"XDG_CONFIG_HOME", xdg.ConfigHome},
			{"XDG_DATA_HOME", xdg.DataHome},
			{"XDG_STATE_HOME", xdg.StateHome},
			{"XDG_CACHE_HOME", xdg.CacheHome},
		},
	}
	if g, err := user.LookupGroupId(u.Gid); err == nil {
		a.Group = g.Name
	}
	for _, key := range []string{"PATH", "DOCKER_HOST", "XDG_RUNTIME_DIR", "LANG", "LC_ALL"} {
		if val := os.Getenv(key); val != "" {
			a.Env = append(a.Env, envVar{key, val})
		}
	}
	return a, nil
}

// portArgs returns the port arguments for --server-daemon. A port of -1 stays
// as the config file has it, which a daemon reads from an empty argument.
func portArgs(sshPort, webPort int) []string {
	arg := func(port int) string {
		if port < 0 {
			return ""
		}
		return strconv.Itoa(port)
	}
	switch {
	case webPort >= 0:
		return []string{arg(sshPort), arg(webPort)}
	case sshPort >= 0:
		return []string{arg(sshPort)}
	default:
		return nil
	}
}

// installRootFile writes a service definition to path. It belongs to root and
// only root can change it, since the system runs what it says at boot; launchd
// refuses one that isn't.
func installRootFile(ctx context.Context, path string, data []byte) error {
	tmp, err := os.CreateTemp("", "ds2-service-*")
	if err != nil {
		return fmt.Errorf("creating temp file: %w", err)
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if err := errors.Join(err, tmp.Close()); err != nil {
		return fmt.Errorf("writing temp file: %w", err)
	}
	return sudo(ctx, "install", "-m", "0644", "-o", "0", "-g", "0", tmp.Name(), path)
}

// sudo runs a command as root. A failure's error says which one it was.
func sudo(ctx context.Context, command string, args ...string) error {
	if err := dsexec.Sudo(ctx, command, args...); err != nil {
		return fmt.Errorf("%s %s: %w", command, strings.Join(args, " "), err)
	}
	return nil
}
