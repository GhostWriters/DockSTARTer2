package commands

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/moby/moby/api/pkg/stdcopy"

	"DockSTARTer2/internal/compose"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/docker"
	"DockSTARTer2/internal/dockercheck"
	"DockSTARTer2/internal/logger"
)

// containerVerb is what a command does to containers: those it names, or with list the
// ones that returns.
type containerVerb struct {
	verb, title, doing string
	run                func(ctx context.Context, container string) error
	list               func(context.Context) ([]string, error)
}

var containerVerbs = func() map[string]containerVerb {
	verbs := map[string]containerVerb{}
	for _, v := range []containerVerb{
		{verb: "start", title: "Start", doing: "Starting", run: docker.StartContainer},
		{verb: "stop", title: "Stop", doing: "Stopping", run: docker.StopContainer},
		{verb: "restart", title: "Restart", doing: "Restarting", run: docker.RestartContainer},
	} {
		verbs["--"+v.verb] = v
		v.list = docker.ListAllContainerNames
		verbs["--"+v.verb+"-all"] = v
		state := "-started"
		v.list = docker.ListRunningContainerNames
		if v.verb == "start" {
			state, v.list = "-stopped", docker.ListStoppedContainerNames
		}
		verbs["--"+v.verb+state] = v
	}
	return verbs
}()

// HandleContainerVerb implements the commands in containerVerbs. Containers' names are
// used as they're typed, whether they're of an app or not. The Docker API takes one at a
// time, so as docker's own commands do, it asks for all of them at once.
func HandleContainerVerb(ctx context.Context, group *CommandGroup, state *CmdState) error {
	if err := dockercheck.Require(ctx); err != nil {
		return err
	}
	verb, names := containerVerbs[group.Command], group.Args
	if verb.list != nil {
		var err error
		if names, err = verb.list(ctx); err != nil {
			return err
		}
		if len(names) == 0 {
			logger.Notice(ctx, "No containers found.")
			return nil
		}
	}

	shown := console.Literal(strings.Join(names, ", "))
	question := fmt.Sprintf("%s container: {{|App|}}%s{{[-]}}?", verb.title, shown)
	answer, err := console.QuestionPrompt(ctx, logger.Notice, "Docker "+verb.title, question, "Y", state.Yes)
	if err != nil {
		return err
	}
	if !answer {
		logger.Notice(ctx, "Not %s: {{|App|}}%s{{[-]}}.", strings.ToLower(verb.doing), shown)
		return nil
	}

	logger.Notice(ctx, "%s container: {{|App|}}%s{{[-]}}.", verb.doing, shown)
	logger.Notice(ctx, "Running: {{|RunningCommand|}}docker %s %s{{[-]}}", verb.verb, console.Literal(strings.Join(names, " ")))

	// The display has the output while it runs, so failures are logged once it's done.
	console.PauseSpinner()
	display := compose.NewContainerVerbDisplay(ctx, verb.verb, names)
	errs := make([]error, len(names))
	var wg sync.WaitGroup
	for i, name := range names {
		wg.Go(func() {
			display.Starting(name)
			errs[i] = verb.run(ctx, name)
			display.Finished(name, errs[i])
		})
	}
	wg.Wait()
	failed := errors.Join(errs...)
	display.Done(failed == nil)
	console.ResumeSpinner()
	for i, err := range errs {
		if err != nil {
			logger.Error(ctx, "Failed to %s '{{|App|}}%s{{[-]}}': %v", verb.verb, console.Literal(names[i]), err)
		}
	}
	return logger.Reported(failed)
}

// HandleContainerLogs implements --logs, which writes the log of a container as it is, to
// the output streams that the container wrote to.
func HandleContainerLogs(ctx context.Context, group *CommandGroup, state *CmdState) error {
	name := group.Args[0]
	if err := dockercheck.Require(ctx); err != nil {
		return err
	}

	var stdout, stderr io.Writer
	if w, ok := ctx.Value(console.TUIWriterKey).(io.Writer); ok {
		stdout, stderr = w, w
	} else {
		stopSpinner := console.StartSpinner()
		defer stopSpinner()
		stdout = console.SpinnerSafeWriter(os.Stdout)
		stderr = console.SpinnerSafeWriter(os.Stderr)
	}

	followFlag := ""
	if state.Follow {
		followFlag = "-f "
	}
	shown := console.Literal(name)
	logger.Notice(ctx, "Running: {{|RunningCommand|}}docker logs %s%s{{[-]}}", followFlag, shown)

	logCtx := ctx
	if state.Follow {
		// Ctrl+C ends only this, not the commands after it.
		var cancel context.CancelFunc
		logCtx, cancel = context.WithCancel(ctx)
		console.SetInterruptScope(cancel)
		defer console.SetInterruptScope(nil)
	}

	isTTY, err := docker.ContainerIsTTY(ctx, name)
	if err != nil {
		return logger.Errorf("Failed to inspect '{{|App|}}%s{{[-]}}': %w", shown, err)
	}
	rc, err := docker.ContainerLogs(logCtx, name, state.Follow)
	if err != nil {
		if logStreamEnd(logCtx, err) == nil {
			return nil // Ctrl+C while the stream was being set up
		}
		return logger.Errorf("Failed to get logs for '{{|App|}}%s{{[-]}}': %w", shown, err)
	}
	var copyErr error
	if isTTY {
		_, copyErr = io.Copy(stdout, rc)
	} else {
		_, copyErr = stdcopy.StdCopy(stdout, stderr, rc)
	}
	_ = rc.Close()
	if err := logStreamEnd(logCtx, copyErr); err != nil {
		return logger.Errorf("Lost the log stream for '{{|App|}}%s{{[-]}}': %w", shown, err)
	}
	return nil
}

// logStreamEnd returns the error a log stream ended with, or nil when it ended
// because its context was canceled: Ctrl+C stopping a follow isn't a failure, so
// the commands after it still run. Whatever the read fails with once the stream is
// cut (not always context.Canceled) is part of that stop.
func logStreamEnd(streamCtx context.Context, copyErr error) error {
	if copyErr == nil || streamCtx.Err() != nil || errors.Is(copyErr, context.Canceled) {
		return nil
	}
	return copyErr
}

func init() {
	Handle(withGroupState(HandleContainerVerb), slices.Collect(maps.Keys(containerVerbs))...)
	Handle(withGroupState(HandleContainerLogs), "--logs")
}
