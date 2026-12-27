package serve

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"time"

	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/sessionlocks"
)

// StartDaemon runs the program at execPath as a server in the background,
// passing it args after --server-daemon, and waits until it is up. It logs
// only to the log file. --non-interactive is always given: there is no
// terminal to answer a prompt (e.g. the one-time setcap offer) from.
func StartDaemon(ctx context.Context, execPath string, args []string) (pid int, err error) {
	cmd := exec.Command(execPath, append([]string{"--non-interactive", "--server-daemon"}, args...)...)
	cmd.SysProcAttr = detached()
	if err := cmd.Start(); err != nil {
		return 0, fmt.Errorf("starting the server: %w", err)
	}
	pid = cmd.Process.Pid

	ended := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(ended)
	}()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	timeout := time.After(30 * time.Second)
	for {
		select {
		case <-ctx.Done():
			return pid, ctx.Err()
		case <-ended:
			return pid, logger.Errorf("the server stopped as it started; see '%s'", console.FormatFilePath(logger.GetLogFilePath()))
		case <-timeout:
			return pid, errors.New("the server is taking long to start")
		case <-ticker.C:
			if slices.ContainsFunc(sessionlocks.Sessions.ListServerInfos(), func(s sessionlocks.ServerInfo) bool { return s.PID == pid }) {
				return pid, nil
			}
		}
	}
}
