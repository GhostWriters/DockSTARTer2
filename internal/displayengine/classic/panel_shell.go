package classic

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"DockSTARTer2/internal/console"
	dsexec "DockSTARTer2/internal/exec"
	"DockSTARTer2/internal/logger"
)

// shellTask returns the task that runs command as a shell command, with sudo or
// without. It's for the System Console only.
//
// In a session of DS2's own server every one takes the sudo password: the users of
// one share this process, and being let in to DS2 doesn't show that someone may use
// the machine. Whoever has DS2 in a terminal of their own has a shell anyway.
func (m *PanelModel) shellTask(command string, sudo bool) (panelTask, error) {
	if m.PanelMode != "system" {
		return nil, errors.New("Shell commands ('!'/'!!') are only allowed in System Console. Switch to 'System Console' for shell access.")
	}
	if command == "" {
		return nil, errors.New("There is no command after the '!'.")
	}
	remote := m.connType != "local"
	argv, err := shellArgv(command, remote)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, out io.Writer) error {
		if sudo {
			return runWithSudo(ctx, command, argv, remote, out)
		}
		if remote {
			if err := verifySudo(ctx, command); err != nil {
				return err
			}
		}
		return runCommand(exec.CommandContext(ctx, argv[0], argv[1:]...), out)
	}, nil
}

// shellArgv returns the program and arguments of command, a single plain one, unless
// it's one the console won't run. No shell gets to see it, so a blocked word has
// nothing left to hide behind.
func shellArgv(command string, remote bool) ([]string, error) {
	argv, err := parseShellArgs(command)
	if err != nil {
		return nil, err
	}
	if err := checkProgram(argv[0], remote); err != nil {
		return nil, err
	}
	if remote {
		if bad := findSensitivePathArg(argv); bad != "" {
			return nil, logger.Errorf("'%s' refers to a file the console won't touch.", styleBlockedPathArg(bad))
		}
	}
	if runtime.GOOS == "windows" {
		// Most of its commands are cmd's own. DS2 is only developed there.
		return []string{"cmd", "/c", command}, nil
	}
	return argv, nil
}

// remotePrograms are the only ones that a session of DS2's own server may run. Left
// out on purpose, common as they are, are those that can run any other program: find
// (-exec), tar (--checkpoint-action), rsync (-e), xargs, env, nice, timeout and
// watch, interpreters (awk, perl, python), pagers and editors (less, man, vi), ssh and
// nc, git (-c core.pager=), docker (a container with a bind mount of the host is as
// good as root there; DS2 has commands of its own for it), ip (netns exec) and
// systemctl (a unit file can be made with cp).
var remotePrograms = []string{
	"ls", "cat", "head", "tail", "grep", "wc", "du", "df", "ps", "free",
	"uptime", "uname", "hostname", "whoami", "id", "date", "stat", "file",
	"which", "pwd", "top",
	"ping", "curl", "wget", "ss", "dig", "nslookup", "traceroute",
	"cp", "mv", "mkdir", "rmdir", "rm", "touch", "chmod", "chown", "ln",
	"echo",
}

// checkProgram returns the reason why the console doesn't run program, nil if it does.
func checkProgram(program string, remote bool) error {
	name := filepath.Base(program)
	switch {
	case strings.EqualFold(name, "sudo"):
		return logger.Errorf("'{{|UserCommand|}}sudo{{[-]}}' isn't allowed in '!' commands. Use '!!' to run a command with sudo.")
	case isDS2Prefix(name):
		return logger.Errorf("'{{|UserCommand|}}%s{{[-]}}' isn't allowed in '!' and '!!' commands. DS2 commands don't need a shell prefix.", console.Literal(program))
	case remote && !slices.Contains(remotePrograms, program):
		// Not by a path either: any file can be called "ls".
		return logger.Errorf("'{{|UserCommand|}}%s{{[-]}}' is not on the console's allowed command list.", console.Literal(program))
	}
	return nil
}

// runCommand runs cmd, writing its output to w.
func runCommand(cmd *exec.Cmd, w io.Writer) error {
	cmd.Stdout = w
	cmd.Stderr = w
	// Something it started may keep its output open after it has ended.
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Run(); !errors.Is(err, exec.ErrWaitDelay) {
		return err
	}
	return nil
}

// runWithSudo runs argv with sudo, asking for the password if sudo wants one, or if the
// session has to show that it knows it. On Windows, which has no sudo like it, the
// command then runs without.
func runWithSudo(ctx context.Context, command string, argv []string, remote bool, out io.Writer) error {
	needed, err := dsexec.NeedsPassword(ctx)
	if err != nil {
		return err
	}
	password := ""
	if remote || needed {
		if password, err = askSudoPassword(ctx, "Password required to run:", "sudo "+command); err != nil {
			return err
		}
		if remote {
			if err := dsexec.CheckPassword(ctx, password); err != nil {
				return err
			}
		}
	}
	switch {
	case runtime.GOOS == "windows":
		return runCommand(exec.CommandContext(ctx, argv[0], argv[1:]...), out)
	case needed:
		return runCommand(dsexec.WithPassword(ctx, password, argv...), out)
	default:
		// The command would get a password that sudo doesn't read as its input.
		return runCommand(dsexec.WithoutPassword(ctx, argv...), out)
	}
}

// verifySudo asks for the sudo password before command runs.
func verifySudo(ctx context.Context, command string) error {
	password, err := askSudoPassword(ctx, "Confirm sudo access to run:", command)
	if err != nil {
		return err
	}
	return dsexec.CheckPassword(ctx, password)
}

// askSudoPassword asks for the sudo password. question tells what for, command
// being what it lets run.
func askSudoPassword(ctx context.Context, question, command string) (string, error) {
	silent := func(context.Context, any, ...any) {} // the command's own line tells it all
	return console.TextPrompt(ctx, silent, "Sudo Password", question+"\n  {{|UserCommand|}}"+console.Literal(command)+"{{[-]}}", true, console.PromptValue{})
}
