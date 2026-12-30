package compose

import (
	"context"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/GhostWriters/semstyle"
	"github.com/compose-spec/compose-go/v2/types"
	dockercommand "github.com/docker/cli/cli/command"
	cliflags "github.com/docker/cli/cli/flags"
	"github.com/docker/compose/v5/pkg/api"
	composev5 "github.com/docker/compose/v5/pkg/compose"
	"github.com/moby/moby/api/types/container"
	mobyclient "github.com/moby/moby/client"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/dockercheck"
	"DockSTARTer2/internal/dockerlayout"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/strutil"
)

// setPullPolicy sets the pull policy on all services in the project.
func setPullPolicy(project *types.Project, policy string) {
	for name, svc := range project.Services {
		svc.PullPolicy = policy
		project.Services[name] = svc
	}
}

// DepsMode is how a compose command's requested apps extend to the services around them.
type DepsMode int

const (
	DepsDefault DepsMode = iota // the command's own default (see includesDependencies)
	DepsInclude                 // -D: also the services the command affects (see includesDependents)
	DepsNone                    // --no-deps: the requested apps only, no dependencies or dependents
)

// ExecuteCompose executes Docker Compose commands
func ExecuteCompose(ctx context.Context, yes bool, force bool, deps DepsMode, command string, appNames ...string) error {
	conf := config.LoadAppConfig()

	composeFile := filepath.Join(conf.ComposeDir, constants.ComposeFileName)
	merge := command == "merge" || command == "generate"

	// For merge/generate: do an upfront read-only check before prompting
	if merge {
		if !force && !NeedsYMLMerge(ctx, false) {
			logger.Notice(ctx, "Enabled app templates already merged to '"+console.FormatFilePath(composeFile)+"'.")
			return nil
		}
	} else {
		// Every other subcommand talks to the daemon -- fail clearly up
		// front (before any prompt) if it's missing or too old, instead of
		// a low-level SDK error partway through. merge/generate are pure
		// file generation and must keep working without Docker.
		if err := dockercheck.Require(ctx); err != nil {
			return err
		}
	}

	// Filter words (see filter.go) become the services they leave, before anything
	// below sees the names.
	if !merge && hasFilterWords(appNames) {
		if command == "run" {
			return logger.Errorf("{{|UsageCommand|}}-c run{{[-]}} takes a job name, not a filter.")
		}
		names, err := applyServiceFilter(ctx, command, deps, appNames)
		if err != nil {
			return err
		}
		appNames = names
	}

	// Build nice names for display
	var appNamesJoined string
	if command == "run" {
		if err := checkJob(ctx, conf, appNames[0]); err != nil {
			return cannotRunJob(appNames[0], err)
		}
		appNamesJoined = console.Literal(appNames[0]) // a job, not an app
	} else if len(appNames) > 0 {
		var niceNames []string
		for _, appName := range appNames {
			niceNames = append(niceNames, appenv.StyledInstanceName(ctx, appName))
		}
		appNamesJoined = strings.Join(niceNames, ", ")
		// Name the services beyond the requested ones that the command will act on too,
		// from the depends_on the next merge will produce (nothing is written yet).
		if !merge && command != statusCommand {
			project, err := previewDependencies(ctx)
			switch {
			case err != nil:
				logger.Warn(ctx, "Can't list the services this affects from the app templates: %v", err)
			case project != nil:
				appNamesJoined += extraServicesText(ctx, project, command, deps, appNames)
			}
		}
	}

	if appNamesJoined != "" {
		appNamesJoined = "{{|App|}}" + appNamesJoined + "{{[-]}}"
	}
	question, yesNotice, noNotice := commandTextFor(command, appNamesJoined, console.FormatFilePath(composeFile))

	// --- PROMPT FIRST — no file modifications until user confirms ---
	// Status changes nothing, so it doesn't ask.
	if command != statusCommand {
		answer, err := console.QuestionPrompt(ctx, logger.Notice, "Docker Compose", question, "Y", yes)
		if err != nil {
			return err
		}
		if !answer {
			logger.Notice(ctx, noNotice)
			return nil
		}
	}

	logger.Notice(ctx, yesNotice)

	// For merge/generate: just run MergeYML and return
	if merge {
		return MergeYML(ctx, force)
	}

	// For all other operations: merge first (now that user confirmed), then run SDK operation
	if command != "down" && command != "stop" && command != "start" && command != "kill" &&
		command != "pause" && command != "unpause" && command != "rm" && command != statusCommand {
		if err := MergeYML(ctx, force); err != nil {
			return err
		}
	}

	project, err := loadMergedProject(ctx, conf)
	if err != nil {
		return fmt.Errorf("Can't load the compose files: %w", err)
	}

	// Add infrastructure labels required by the compose SDK
	for i, s := range project.Services {
		s.CustomLabels = s.CustomLabels.
			Add(api.ProjectLabel, project.Name).
			Add(api.ServiceLabel, s.Name).
			Add(api.VersionLabel, api.ComposeVersion).
			Add(api.WorkingDirLabel, project.WorkingDir).
			Add(api.ConfigFilesLabel, strings.Join(project.ComposeFiles, ",")).
			Add(api.OneoffLabel, "False")
		project.Services[i] = s
	}

	// run: the job, made a service with its dependencies, as compose's run does.
	var job *jobRun
	if command == "run" {
		if project, job, err = prepareJobRun(project, appNames[0]); err != nil {
			return cannotRunJob(appNames[0], err)
		}
	}

	// The full project, before the filter below: the dependency lines need every
	// service's depends_on, -D finds the requested services' dependents in it, and
	// restart hands it to compose so it can add their restart: true dependents.
	fullProject := project
	dependencies := projectDependencies(fullProject)

	// Filter to requested services if specified, with the services the command brings:
	// their dependencies for commands that bring services up (includesDependencies), or
	// with -D on the others, the services that depend on them (includesDependents).
	if len(appNames) > 0 && job == nil {
		if includesDependents(command, deps) {
			project, err = fullProject.WithSelectedServices(withDependents(fullProject, appNames, false), types.IgnoreDependencies)
		} else {
			selection := types.IgnoreDependencies
			if includesDependencies(command, deps) {
				selection = types.IncludeDependencies
			}
			project, err = project.WithSelectedServices(appNames, selection)
		}
		if err != nil {
			return fmt.Errorf("failed to filter project services: %w", err)
		}
	}

	if startsContainers(command) {
		if ok, err := prepareFolders(ctx, conf, project, yes); err != nil {
			return err
		} else if !ok {
			logger.Notice(ctx, noNotice)
			return nil
		}
	}

	serviceNames := slices.Sorted(maps.Keys(project.Services))
	// targets are the services pause, unpause and kill act on, from their containers'
	// states (filtered); without those, compose picks them itself.
	var targets []string
	filtered := false

	// outStream is where the themed processor writes its final output (real stdout, or the
	// TUI writer in GUI mode). The processor owns all output, so the SDK streams below are
	// always discarded and there is no separate error stream to manage.
	var outStream io.Writer = os.Stdout
	var bus api.EventProcessor

	// Detect TUI writer (GUI program box or console panel). The live CLI viewport draws on
	// stderr and dumps its final content to stdout, so it's only usable when BOTH stdout and
	// stderr are terminals. If either is redirected (and there's no TUI), run in static mode:
	// render silently and write the final output once to stdout.
	tuiWriter, hasTUIWriter := ctx.Value(console.TUIWriterKey).(io.Writer)
	staticOut := !hasTUIWriter && (!console.IsStdoutTTY() || !console.IsTTY())

	if hasTUIWriter {
		outStream = tuiWriter
	}

	// The themed event processor owns all output in every mode (TTY, TUI, and redirected),
	// so the SDK's own CLI streams are discarded, except a run job's output, which goes
	// to the display (jobOutput).
	cliOut, cliErr := io.Discard, io.Discard
	var jobOut *jobOutput
	if job != nil {
		jobOut = &jobOutput{name: job.name}
		cliOut, cliErr = jobOut, jobOut
	}

	// Initialize Docker CLI
	dockerCLI, err := dockercommand.NewDockerCli(
		dockercommand.WithInputStream(os.Stdin),
		dockercommand.WithOutputStream(cliOut),
		dockercommand.WithErrorStream(cliErr),
	)
	if err != nil {
		return fmt.Errorf("failed to create docker CLI: %w", err)
	}
	if err := dockerCLI.Initialize(&cliflags.ClientOptions{}); err != nil {
		return fmt.Errorf("failed to initialize docker CLI: %w", err)
	}

	{
		// The display lists what compose acts on: for a plain restart, the requested
		// services plus the restart: true dependents compose adds to them.
		displayProject := project
		if len(appNames) > 0 && command == "restart" && deps == DepsDefault {
			names := withDependents(fullProject, serviceNames, true)
			if dp, err := fullProject.WithSelectedServices(names, types.IgnoreDependencies); err == nil {
				displayProject = dp
			}
		}
		imageServices := make(map[string][]string)
		containerToService := make(map[string]string)
		for name, svc := range displayProject.Services {
			if job != nil && name == job.name {
				continue // the job has its own row, with its image under it
			}
			if svc.Image != "" {
				imageServices[svc.Image] = append(imageServices[svc.Image], name)
			}
			// Map container_name back to service name so SDK events normalize correctly.
			if svc.ContainerName != "" && svc.ContainerName != name {
				containerToService[svc.ContainerName] = name
			}
		}
		preRun := make(map[string]string)          // service → container state before the run, for the dependency lines
		preRunImage := make(map[string]string)     // service → the image ID its container ran
		statusRunning := make(map[string][]string) // status: service → its running containers, whose health it tracks
		// Also query running containers to map their actual names (which may include
		// random suffixes like "<project>-<service>-<random>") to service names via label.
		f := mobyclient.Filters{}
		f.Add("label", api.ProjectLabel+"="+project.Name)
		if result, err := dockerCLI.Client().ContainerList(ctx, mobyclient.ContainerListOptions{
			All:     true,
			Filters: f,
		}); err == nil {
			for _, ctr := range result.Items {
				svcName := ctr.Labels[api.ServiceLabel]
				if svcName == "" {
					continue
				}
				preRun[svcName] = preRunState(ctr)
				preRunImage[svcName] = ctr.ImageID
				for _, rawName := range ctr.Names {
					cname := strings.TrimPrefix(rawName, "/")
					if cname != svcName {
						containerToService[cname] = svcName
					}
					if command == statusCommand && ctr.State == container.StateRunning {
						statusRunning[svcName] = append(statusRunning[svcName], cname)
					}
				}
			}
			targets, filtered = teardownTargets(command, serviceNames, preRun)
		} else if command == statusCommand {
			// A run goes ahead without the states; status would show every service as having
			// no container, so it can't report anything.
			return fmt.Errorf("Can't read the containers' states from Docker: %w", err)
		}
		imageOrder := make([]string, 0, len(imageServices))
		for img, svcs := range imageServices {
			sort.Strings(svcs)
			imageServices[img] = svcs
			imageOrder = append(imageOrder, img)
		}
		sort.Slice(imageOrder, func(i, j int) bool {
			return imageBaseName(imageOrder[i]) < imageBaseName(imageOrder[j])
		})
		var updateFn func([]string)
		if hasTUIWriter {
			updateFn = console.ReplaceOutputFuncFromContext(ctx)
		}
		bus = NewConsoleEventProcessor(ctx, outStream, command, imageServices, imageOrder, containerToService, project.Name, !conf.Appearance.ForConnType(console.ConnTypeFromContext(ctx)).LineCharacters, console.VerboseLevelFor(ctx), staticOut, updateFn, dockerCLI.Client())
		if p, ok := bus.(*consoleEventProcessor); ok {
			p.dependsOn = dependencies
			p.servicePorts = make(map[string][]types.ServicePortConfig, len(fullProject.Services))
			for name, svc := range fullProject.Services {
				p.servicePorts[name] = svc.Ports
			}
			if command == "up" || command == "update" {
				p.predictPortConflicts(ctx, slices.Collect(maps.Keys(displayProject.Services)))
			}
			p.preRun = preRun
			p.preRunImage = preRunImage
			p.statusRunning = statusRunning
			p.registryAuth = func(img string) string {
				auth, _ := dockercommand.RetrieveAuthTokenFromImage(dockerCLI.ConfigFile(), img) // as a pull sends it
				return auth
			}
			p.jobs = jobDecls(project)
			p.models = modelDecls(project)
			p.serviceModels = serviceModelDecls(project)
			p.modelSettings = modelSettingsDecls(project)
			if len(p.models) > 0 && ensuresModels(command) {
				if path, problem := modelPlugin(dockerCLI); problem != "" {
					p.failModels(problem)
				} else {
					p.modelSettingsBefore = readModelSettings(ctx, path, p.models)
				}
			}
			if len(p.models) > 0 && command == statusCommand {
				// Which models the runner has pulled, as compose asks before pulling.
				path, problem := modelPlugin(dockerCLI)
				if problem == "" {
					if onDisk, err := readModelsOnDisk(ctx, path); err != nil {
						problem = err.Error()
					} else {
						p.modelsOnDisk = onDisk
					}
				}
				if problem != "" {
					p.modelsUnknown = true
					logger.Warn(ctx, "Can't tell whether the models are pulled: %s", problem)
				}
			}
			p.projectNetworks = len(displayProject.Networks)
			// The networks and volumes the listed services use, and which of them exist
			// before the run, for their sections' groups.
			p.networks = resourceDecl{exists: map[string]bool{}}
			for _, n := range displayProject.Networks {
				p.networks.names = append(p.networks.names, n.Name)
			}
			if res, err := dockerCLI.Client().NetworkList(ctx, mobyclient.NetworkListOptions{}); err == nil {
				for _, n := range res.Items {
					p.networks.exists[n.Name] = true
				}
			}
			p.volumes = resourceDecl{exists: map[string]bool{}}
			for _, v := range displayProject.Volumes {
				p.volumes.names = append(p.volumes.names, v.Name)
			}
			if res, err := dockerCLI.Client().VolumeList(ctx, mobyclient.VolumeListOptions{}); err == nil {
				for _, v := range res.Items {
					p.volumes.exists[v.Name] = true
				}
			}
			if job != nil {
				p.runJob, p.runJobImage = job.name, job.image
			}
		}
	}

	defer routeSDKLogs(ctx)()
	held := &heldDone{EventProcessor: bus}
	var events api.EventProcessor = held
	var display *lazyDisplay
	if job != nil {
		// RunJob opens no operation, so the display starts with its first event.
		display = &lazyDisplay{p: bus.(*consoleEventProcessor)}
		jobOut.display = display
		events = display
	}
	srv, err := composev5.NewComposeService(dockerCLI,
		composev5.WithOutputStream(cliOut),
		composev5.WithErrorStream(cliErr),
		composev5.WithEventProcessor(events),
		composev5.WithPrompt(confirmComposePrompt),
	)
	if err != nil {
		return fmt.Errorf("failed to create compose service: %w", err)
	}

	logNames := appNames
	if filtered {
		logNames = targets
	}
	logRunning := func(opArgs ...string) {
		fullCmd := []string{"docker", "compose", "--project-directory", conf.ComposeDir + "/"}
		fullCmd = append(fullCmd, opArgs...)
		// docker compose's up and restart take --no-deps; its pull drops --include-deps instead.
		if deps == DepsNone && len(logNames) > 0 && (opArgs[0] == "up" || opArgs[0] == "restart") {
			fullCmd = append(fullCmd, "--no-deps")
		}
		fullCmd = append(fullCmd, logNames...)
		logger.Notice(ctx, "Running: {{|RunningCommand|}}%s{{[-]}}", strings.Join(fullCmd, " "))
	}

	// Suppress logger output during the SDK operation so log lines don't
	// interleave with the compose display. logRunning above uses ctx (unsuppressed)
	// so the "Running:" line still appears before the display takes over.
	sdkCtx := ctx
	if hasTUIWriter {
		sdkCtx = logger.AlreadyShown(ctx)
	}
	// nothingToDo opens and closes operation op on the display, as compose would, for a
	// command left with no service to act on: the display shows each in its group.
	nothingToDo := func(op string) error {
		events.Start(sdkCtx, op)
		events.Done(op, true)
		return nil
	}

	// Execute the operation via SDK.
	// Pause our spinner just before calling the SDK — it has its own progress display.
	console.PauseSpinner()
	defer console.ResumeSpinner()
	if job != nil {
		logRunning("run")
		display.ctx = sdkCtx
		return runJobCommand(ctx, sdkCtx, srv, project, job, display, jobOut, hasTUIWriter || console.IsTUIEnabled())
	}
	// requested has the services the command was asked for, none for all of them, and
	// acting those that kill, pause and unpause act on.
	var requested []string
	if len(appNames) > 0 {
		requested = serviceNames
	}
	acting := requested
	if filtered {
		acting = targets
	}
	run := func() error {
		switch command {
		case "create":
			logRunning("create", "--remove-orphans")
			return srv.Create(sdkCtx, project, api.CreateOptions{RemoveOrphans: true, Services: requested})
		case "kill":
			if filtered && len(targets) == 0 {
				return nothingToDo("kill")
			}
			logRunning("kill")
			return srv.Kill(sdkCtx, project.Name, api.KillOptions{Project: project, Services: acting})
		case "start":
			logRunning("start")
			return srv.Start(sdkCtx, project.Name, api.StartOptions{Project: project, AttachTo: requested})
		case "rm":
			// DS2 has already asked; Force skips compose's own confirmation, as rm -f does.
			logRunning("rm", "-f")
			return srv.Remove(sdkCtx, project.Name, api.RemoveOptions{Project: project, Force: true, Services: requested})
		case "down":
			// The requested services' project keeps compose from also taking down their
			// dependents, which without it it finds from container labels. Orphans go
			// only on a full down, so taking down one app never removes another's
			// container.
			all := len(appNames) == 0
			if all {
				logRunning("down", "--remove-orphans")
			} else {
				logRunning("down")
			}
			return srv.Down(sdkCtx, project.Name, api.DownOptions{Project: project, Services: requested, RemoveOrphans: all})
		case "pause":
			if filtered && len(targets) == 0 {
				return nothingToDo("pause")
			}
			logRunning("pause")
			return srv.Pause(sdkCtx, project.Name, api.PauseOptions{Services: acting})
		case "pull":
			if includesDependencies(command, deps) {
				logRunning("pull", "--include-deps")
			} else {
				logRunning("pull")
			}
			return srv.Pull(sdkCtx, project, api.PullOptions{})
		case statusCommand:
			return nothingToDo(statusCommand) // no compose operation: the display's checks are the status
		case "restart":
			logRunning("restart")
			return srv.Restart(sdkCtx, project.Name, api.RestartOptions{Project: fullProject, NoDeps: deps == DepsNone, Services: requested})
		case "stop":
			logRunning("stop")
			return srv.Stop(sdkCtx, project.Name, api.StopOptions{Services: requested})
		case "unpause":
			if filtered && len(targets) == 0 {
				return nothingToDo("unpause")
			}
			logRunning("unpause")
			return srv.UnPause(sdkCtx, project.Name, api.PauseOptions{Services: acting})
		default: // up and update
			pull := types.PullPolicyAlways
			if command == "up" {
				pull = types.PullPolicyMissing
			}
			logRunning("up", "-d", "--remove-orphans", "--pull", pull)
			setPullPolicy(project, pull)
			return srv.Up(sdkCtx, project, api.UpOptions{
				Create: api.CreateOptions{RemoveOrphans: true},
				Start:  api.StartOptions{Project: project},
			})
		}
	}
	err = run()
	held.release(err)
	reportUnhealthy(ctx, bus)
	reportDown(ctx, bus)
	reportUpdates(ctx, bus)
	// A job the engine has with a different spec: remove it and run again to register it.
	if name, ok := changedJobName(err); ok && registersJobs(command) {
		again, rerr := reregisterChangedJobs(ctx, yes, dockerCLI, project, name, command)
		if again {
			return ExecuteCompose(context.WithValue(ctx, jobsReregisteredKey{}, true), true, force, deps, command, appNames...)
		}
		if rerr != nil {
			return fmt.Errorf("Can't remove the jobs registered with different settings: %w", rerr)
		}
	}
	return reportFailures(ctx, bus, err)
}

// cannotRunJob says why the job a user named can't be run.
func cannotRunJob(name string, err error) error {
	return logger.Errorf("Can't run job {{|App|}}%s{{[-]}}: %s", console.Literal(name), logger.ErrorText(err))
}

// heldDone passes compose's events on, holding back its Done, the call's last
// event, until the SDK call returns: the display then gets the call's error
// (setRunError) before Done draws its final frame.
type heldDone struct {
	api.EventProcessor
	op      string
	success bool
	held    bool
}

// Done holds compose's Done for release.
func (h *heldDone) Done(op string, success bool) {
	h.op, h.success, h.held = op, success, true
}

// release hands err to the display and passes on the Done compose sent, if any.
func (h *heldDone) release(err error) {
	if !h.held {
		return
	}
	if p, ok := h.EventProcessor.(*consoleEventProcessor); ok {
		p.setRunError(err)
	}
	h.EventProcessor.Done(h.op, h.success)
}

// confirmComposePrompt answers the compose SDK's own confirmations yes, silently: DS2
// asks before running a command, and the SDK's default prompt prints to stdout and
// answers no, which cancels the command.
func confirmComposePrompt(string, bool) (bool, error) {
	return true, nil
}

// withDependents returns names plus every service that depends on one of them, directly
// or through another; with onlyRestart, only through restart: true entries, the ones
// compose's restart follows.
func withDependents(project *types.Project, names []string, onlyRestart bool) []string {
	out := slices.Clone(names)
	for added := true; added; {
		added = false
		for name, svc := range project.Services {
			if slices.Contains(out, name) {
				continue
			}
			for dep, cfg := range svc.DependsOn {
				if slices.Contains(out, dep) && (cfg.Restart || !onlyRestart) {
					out = append(out, name)
					added = true
					break
				}
			}
		}
	}
	return out
}

// takesDown reports whether command stops, removes or restarts services rather than
// bringing them up.
func takesDown(command string) bool {
	switch command {
	case "stop", "kill", "pause", "unpause", "rm", "down", "restart":
		return true
	}
	return false
}

// includesDependencies reports whether command's requested services bring their
// dependencies with them: commands that bring services up do, as docker compose up
// does, unless --no-deps. Status shows the services asked for; their needs lines name
// the dependencies' states.
func includesDependencies(command string, deps DepsMode) bool {
	return !takesDown(command) && command != statusCommand && deps != DepsNone
}

// includesDependents reports whether command's requested services bring the services
// that depend on them: with -D, commands that take services down (or restart them) do,
// since those services stop working without them.
func includesDependents(command string, deps DepsMode) bool {
	return takesDown(command) && deps == DepsInclude
}

// extraServices returns the services beyond names that command will act on too: the
// dependencies it brings, or the services that depend on them, which for a plain
// restart (restartOnly) are only the restart: true ones compose adds.
func extraServices(project *types.Project, command string, deps DepsMode, names []string) (dependencies, dependents []string, restartOnly bool) {
	if includesDependencies(command, deps) {
		if p, err := project.WithSelectedServices(names, types.IncludeDependencies); err == nil {
			for name := range p.Services {
				if !slices.Contains(names, name) {
					dependencies = append(dependencies, name)
				}
			}
		}
	}
	if includesDependents(command, deps) || command == "restart" && deps == DepsDefault {
		restartOnly = !includesDependents(command, deps)
		for _, name := range withDependents(project, names, restartOnly) {
			if !slices.Contains(names, name) {
				dependents = append(dependents, name)
			}
		}
	}
	slices.Sort(dependencies)
	slices.Sort(dependents)
	return dependencies, dependents, restartOnly
}

// extraServicesText returns the extra services command acts on, for appending to the
// requested apps' names in its question and notices, or "" when there are none.
func extraServicesText(ctx context.Context, project *types.Project, command string, deps DepsMode, names []string) string {
	dependencies, dependents, restartOnly := extraServices(project, command, deps, names)
	possessive, object := "its", "it"
	if len(names) > 1 {
		possessive, object = "their", "them"
	}
	nice := func(list []string) string {
		out := make([]string, len(list))
		for i, name := range list {
			out[i] = appenv.StyledInstanceName(ctx, name)
		}
		return strings.Join(out, ", ")
	}
	var text string
	if len(dependencies) > 0 {
		text += "{{[-]}}, and " + possessive + " dependencies: " + nice(dependencies)
	}
	switch {
	case len(dependents) > 0 && restartOnly:
		text += "{{[-]}}, and the apps that restart with " + object + ": " + nice(dependents)
	case len(dependents) > 0:
		text += "{{[-]}}, and the apps that depend on " + object + ": " + nice(dependents)
	}
	// With --no-deps, name what the command would otherwise have brought.
	if deps == DepsNone {
		skipped, skippedDependents, _ := extraServices(project, command, DepsDefault, names)
		if len(skipped) > 0 {
			text += "{{[-]}}, without " + possessive + " dependencies: " + nice(skipped)
		}
		if len(skippedDependents) > 0 {
			text += "{{[-]}}, without the apps that restart with " + object + ": " + nice(skippedDependents)
		}
	}
	return text
}

// reportUnhealthy warns about every container left unhealthy, including one whose
// health check also failed the operation. Like compose without --wait, it doesn't
// change the result.
func reportUnhealthy(ctx context.Context, bus api.EventProcessor) {
	p, ok := bus.(*consoleEventProcessor)
	if !ok {
		return
	}
	svcs := p.unhealthyServices()
	if len(svcs) == 0 {
		return
	}
	logger.Warn(ctx, "%s %d unhealthy %s:", p.recapLead(), len(svcs), strutil.Plural(len(svcs), "container", "containers"))
	for _, svc := range svcs {
		logger.Warn(ctx, "  %s{{|DockerColon|}}:{{[-]}} health check failing", dockerlayout.StyleServiceName(svc))
	}
}

// reportDown warns about every container of the run's services that ended up restarting,
// dead or exited non-zero, with its state and log lines as the display shows them, and
// who needs it. Like the unhealthy list, it doesn't change the result.
func reportDown(ctx context.Context, bus api.EventProcessor) {
	p, ok := bus.(*consoleEventProcessor)
	if !ok {
		return
	}
	const logPrefixW = len("2006-01-02 15:04:05 [WARN  ] ")
	for _, line := range p.downSummaryLines(max(outputWidth(ctx)-logPrefixW-4, minDetailW)) {
		logger.Warn(ctx, "%s", line)
	}
}

// reportUpdates lists, after status's display, the images with an update found, as
// information, and the images whose registry couldn't be asked, as a warning.
func reportUpdates(ctx context.Context, bus api.EventProcessor) {
	p, ok := bus.(*consoleEventProcessor)
	if !ok {
		return
	}
	updates, failed := p.updateSummaryLines()
	for _, line := range updates {
		logger.Notice(ctx, "%s", line)
	}
	for _, line := range failed {
		logger.Warn(ctx, "%s", line)
	}
}

// reportFailures logs the rows compose gave up on as warnings, under each reason, then
// every failed row of err's operation as errors (err itself when no row failed), and
// returns err marked with logger.Reported, so callers don't log it again. It returns err
// unchanged when no row failed or was given up on.
func reportFailures(ctx context.Context, bus api.EventProcessor, err error) error {
	p, ok := bus.(*consoleEventProcessor)
	if err == nil || !ok {
		return err
	}
	fails := p.failures()
	interrupted := p.interruptions()
	if len(fails) == 0 && len(interrupted) == 0 {
		return err
	}
	// Each message goes under its name, indented and wrapped to the output width less
	// the log line's "yyyy-mm-dd hh:mm:ss [LEVEL ] " prefix.
	const logPrefixW = len("2006-01-02 15:04:05 [ERROR ] ")
	wrapW := max(outputWidth(ctx)-logPrefixW-4, minDetailW)
	// The rows compose gave up on come first, as warnings like in the display, under
	// their own heading, so the errors end the output. Rows given up on for one reason
	// share an entry: the reason, then their names.
	covered := false
	if len(interrupted) > 0 {
		n := 0
		for _, g := range interrupted {
			n += len(g.labels)
		}
		logger.Warn(ctx, "Compose interrupted %s:", strutil.Count(n, "service"))
	}
	for _, g := range interrupted {
		reason := wrapStyled(p.styleReason(g.message), wrapW+2)
		for i, line := range reason {
			if i == len(reason)-1 {
				line += "{{|DockerColon|}}:{{[-]}}"
			}
			logger.Warn(ctx, "  %s", line)
		}
		for _, line := range wrapStyled(strings.Join(g.labels, "{{|DockerColon|}},{{[-]}} "), wrapW) {
			logger.Warn(ctx, "    %s", line)
		}
		covered = covered || strings.Contains(err.Error(), g.message)
	}
	if len(fails) == 0 {
		// No row failed itself (a depends_on wait did, which has no row), so the
		// operation's error is the failure.
		logger.Error(ctx, "Compose failed:")
		for _, line := range wrapStyled(console.Literal(err.Error()), wrapW+2) {
			logger.Error(ctx, "  %s", line)
		}
		reportJobsHint(ctx, err, wrapW+2)
		return logger.Reported(err)
	}
	logger.Error(ctx, "Compose failed with %s:", strutil.Count(len(fails), "error"))
	for _, f := range fails {
		logger.Error(ctx, "  %s{{|DockerColon|}}:{{[-]}}", f.label)
		for _, line := range wrapStyled(f.message, wrapW) {
			logger.Error(ctx, "    %s", line)
		}
		covered = covered || strings.Contains(err.Error(), semstyle.ToPlain(f.message))
	}
	// A condition failure's message covers compose's "dependency failed to start: …" error.
	if !covered && !p.hasConditionErr() {
		for _, line := range wrapStyled(console.Literal(err.Error()), wrapW+2) {
			logger.Error(ctx, "  %s", line)
		}
	}
	reportJobsHint(ctx, err, wrapW+2)
	return logger.Reported(err)
}
