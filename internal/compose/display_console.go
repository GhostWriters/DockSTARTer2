package compose

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/GhostWriters/semstyle"
	"github.com/buger/goterm"
	"github.com/compose-spec/compose-go/v2/types"
	"github.com/containerd/errdefs"
	"github.com/docker/compose/v5/pkg/api"
	dockerclient "github.com/moby/moby/client"

	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/dockerlayout"
	"DockSTARTer2/internal/strutil"
)

// daemonClient is the subset of the Docker client API used for layer inspection,
// container health and port conflicts.
type daemonClient interface {
	ImageInspect(ctx context.Context, imageID string, opts ...dockerclient.ImageInspectOption) (dockerclient.ImageInspectResult, error)
	ImageList(ctx context.Context, options dockerclient.ImageListOptions) (dockerclient.ImageListResult, error)
	Info(ctx context.Context, options dockerclient.InfoOptions) (dockerclient.SystemInfoResult, error)
	ContainerInspect(ctx context.Context, containerID string, options dockerclient.ContainerInspectOptions) (dockerclient.ContainerInspectResult, error)
	Events(ctx context.Context, options dockerclient.EventsListOptions) dockerclient.EventsResult
	ContainerList(ctx context.Context, options dockerclient.ContainerListOptions) (dockerclient.ContainerListResult, error)
	ContainerLogs(ctx context.Context, containerID string, options dockerclient.ContainerLogsOptions) (dockerclient.ContainerLogsResult, error)
	DistributionInspect(ctx context.Context, imageRef string, options dockerclient.DistributionInspectOptions) (dockerclient.DistributionInspectResult, error)
}

// consoleEventProcessor implements api.EventProcessor with a themed live-updating
// display for terminals. Layout per image group:
//
//	svc1: Status, svc2: Status          ← service header (services sharing this image)
//	  image:tag                  Pulled  ← image row
//	    sha256:abc...  [⣿⣿⡀⠀⠀]  Done    ← layer rows (pull progress)
//
// Event classification:
//   - Tasks with no ParentID and a pull/build status text → image tasks
//   - Tasks with no ParentID and a container lifecycle status text → service tasks
//   - Tasks with a ParentID → layer tasks (children of an image task)
const (
	// Layout constants from dockerlayout — change there to affect all Docker output.
	globalIndentW        = dockerlayout.GlobalIndentW
	iconW                = dockerlayout.IconW
	spaceW               = dockerlayout.SpaceW
	sectionStatusTextW   = dockerlayout.SectionStatusTextW
	sectionStatusGutterW = dockerlayout.SectionStatusGutterW
	sectionStatusW       = dockerlayout.SectionStatusW
	sectionChildIndentW  = dockerlayout.SectionChildIndentW
	imageLabelTextW      = dockerlayout.ImageLabelTextW
	timerGutterW         = dockerlayout.TimerGutterW
	sectionHeaderIndent  = dockerlayout.SectionHeaderIndent
	imageLabelW          = dockerlayout.ImageLabelW

	// Compose-specific constants.
	sizeColW          = 8  // width of one fixedSize() value
	sizeSepW          = 1  // width of "/" between current/total sizes
	timerReserveW     = 10 // reserved trailing width for the right-aligned elapsed timer + gutter (e.g. "  9999.9s")
	imageSizesColBase = globalIndentW + iconW + spaceW + sectionStatusW + imageLabelW
	minDetailW        = 20 // narrowest a detail line's text wraps or cuts to
	// summaryHeaderIndentW shifts content lines right to nest under the summary header.
	// Content lines carry their own global indent, so this adds the header's icon + space
	// plus one child-indent step, putting content markers under the 3rd char of the header
	// text (matching how section children nest beneath their section headers elsewhere).
	summaryHeaderIndentW = iconW + spaceW + sectionChildIndentW
)

// Strings derived from width constants — updated automatically when constants change.
var (
	globalIndent       = dockerlayout.GlobalIndent
	sectionChildIndent = dockerlayout.SectionChildIndent
)

var brailleChars = strings.Split("⠀⡀⣀⣄⣤⣦⣶⣷⣿", "")
var asciiProgressChars = []string{" ", ".", ",", ":", ";", "+", "%", "#", "@"}
var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
var asciiSpinnerFrames = []string{"|", "/", "-", "\\"}

type consoleTask struct {
	id        string
	parentID  string
	text      string
	status    api.EventStatus
	current   int64
	total     int64
	percent   int
	startTime time.Time
	endTime   time.Time
	workStart time.Time // first Working event; zero for a task that never worked
	workEnd   time.Time // latest finishing event after workStart
	working   bool      // the latest event was Working
	message   string    // an Error event's message, shown under the row and in the failure summary
	summary   string    // the failure summary's message where it differs from message (styled, or not shown under the row)
	// healthErr marks a service row whose error is compose's report of its failed health
	// check; the row keeps its action, styled with prevStatus, the status before the error.
	healthErr  bool
	prevStatus api.EventStatus
	// conditionErr marks a service row compose didn't start because one of its own
	// required dependencies' conditions wasn't met; its needs lines say which.
	conditionErr bool
	// interrupted marks a row compose gave up on because another row failed; it shows
	// as a warning, with its message.
	interrupted bool
}

// serviceForContainer returns the service a container name belongs to, or name itself
// when it matches none.
func (p *consoleEventProcessor) serviceForContainer(name string) string {
	// Remap container_name back to service name (e.g. "qbittorrentx" -> "qbittorrent")
	if svc, ok := p.containerToService[name]; ok {
		name = svc
	}

	// Container names from down/stop/restart use "<project>-<service>-<n>" format.
	// Strip the project prefix and instance suffix to recover the service name.
	if p.projectName != "" {
		prefix := p.projectName + "-"
		if strings.HasPrefix(name, prefix) {
			trimmed := strings.TrimPrefix(name, prefix)
			// Strip trailing "-<digits>" instance suffix
			if idx := strings.LastIndex(trimmed, "-"); idx >= 0 {
				if _, err := fmt.Sscanf(trimmed[idx+1:], "%d", new(int)); err == nil {
					trimmed = trimmed[:idx]
				}
			}
			// Only use trimmed form if it matches a known service (avoid false matches)
			if _, ok := p.containerToService[trimmed]; ok || p.isKnownServiceName(trimmed) {
				name = trimmed
			}
		}
	}
	return name
}

// interruptedText is the status of a row compose gave up on because another row
// failed, and skippedText that of a row it skipped, such as an optional dependency.
const (
	interruptedText = "Interrupted"
	skippedText     = "Skipped"
	notStartedText  = "Not Started"
)

// isInterruption reports whether an error message is compose giving up on a row
// because another row failed (executor_events.go onNodeAborted and interruption).
func isInterruption(msg string) bool {
	return strings.HasPrefix(msg, "interrupted by ") || strings.HasPrefix(msg, "not started: ")
}

// stripControl removes control characters other than newline and tab from s, so
// text from the daemon or a registry can't send escape sequences to the terminal, and
// breaks the {{[ and {{| that open a style or a link in styled output, with a word
// joiner as cleanOutputLine does: a label or a message from outside must not forge
// either. Other braces stay as they were.
func stripControl(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) {
			return -1
		}
		return r
	}, s)
	return strings.NewReplacer("{{[", "{\u2060{[", "{{|", "{\u2060{|").Replace(s)
}

// markWork records an event's effect on the task's work span.
func (t *consoleTask) markWork(s api.EventStatus) {
	now := time.Now()
	if s == api.Working {
		if t.workStart.IsZero() {
			t.workStart = now
		}
		t.working = true
		return
	}
	if !t.workStart.IsZero() {
		t.workEnd = now
	}
	t.working = false
}

func (t *consoleTask) completed() bool {
	if t.status == api.Done || t.status == api.Error || t.status == api.Warning {
		return true
	}
	// SDK drops "Pull complete" (jm.Progress == nil guard), so "Extracting" is the
	// terminal state for extracted layers — treat it as completed.
	return t.text == "Extracting"
}

type consoleEventProcessor struct {
	out    io.Writer
	ctx    context.Context // set by SDK in Start(); may not have caller's context values
	logCtx context.Context // caller's original context; used for logSummary suppression
	mtx    sync.Mutex
	ticker *time.Ticker
	doneCh chan struct{}

	operation string
	finished  bool     // the SDK call has returned (set in Done)
	succeeded bool     // the SDK call returned without error (set in Done)
	ids       []string // insertion-ordered task IDs
	tasks     map[string]*consoleTask

	// imageIDs: top-level tasks that represent images (pull/build ops)
	imageIDs []string
	// serviceIDs: top-level tasks that represent container lifecycle
	serviceIDs []string
	// networkIDs: top-level tasks that represent network lifecycle (created/removed)
	networkIDs []string
	// volumeIDs: top-level tasks that represent volume lifecycle (created/removed)
	volumeIDs []string
	// jobIDs: the jobs compose reported on, by name, their tasks under jobTaskID
	jobIDs []string
	// jobs is what the project declares about each job, by name (see jobDecls)
	jobs map[string]jobDecl
	// refused marks a run compose refused before doing anything, for its scheduled
	// jobs (setRunError): the rows it never reached show Not Started
	refused bool
	// projectNetworks is how many networks the listed services use, for the header
	projectNetworks int
	// networks and volumes are the ones the listed services use and which of them
	// exist before the run (resourceDecl), for their sections' groups
	networks, volumes resourceDecl
	// runJob and runJobImage are the job -c run runs and its image, "" otherwise
	runJob, runJobImage string
	// jobOutLines is the run job's output, cleaned (cleanOutputLine), and
	// jobOutPartial its last line until the newline ending it arrives
	jobOutLines   []string
	jobOutPartial string
	// forLog marks a render for the log file, whose job output loses its colours
	forLog bool

	// command is the ds2 command name (e.g. "up", "update") used for the summary header.
	command string

	// imageServices is pre-populated from the project config: image -> []serviceName
	imageServices map[string][]string
	// imageOrder is the stable insertion order of imageServices keys (map iteration is random).
	imageOrder []string
	// containerToService maps container_name -> service name for services where they differ.
	containerToService map[string]string
	// projectName is used to strip "<project>-" prefix and "-<n>" suffix from container names.
	projectName string
	// unknownContainers maps raw container name -> assigned "<Unknown N>" id.
	unknownContainers map[string]string
	unknownCount      int

	startTime     time.Time // set when the processor is created, just before the compose call; used for overall elapsed timer in summary
	numLines      int       // lines written in last render
	started       bool
	spinnerFrame  int
	maxLineWidth  int            // widest visible line seen so far; grows but never shrinks
	maxTimerWidth int            // widest timer string seen so far; grows but never shrinks
	noViewport    bool           // when true, skip GlobalViewport activation (e.g. running inside program box)
	updateFn      func([]string) // called each render tick in noViewport mode instead of writing to out
	lastSentLines []string       // last lines sent via updateFn; skip if unchanged
	asciiMode     bool           // when true, use ASCII spinners, icons, and progress bar chars
	verbosity     int            // verbosity level (dockerlayout.VerboseDetails, VerboseLayers)
	staticOut     bool           // when true (redirected stdout, no TTY/TUI), skip live rendering and emit final lines once in Done
	table         bool           // draw the output and the log as a table (tableLines)
	tableLineW    int            // the table's detail cell width so far, which only grows
	forceSummary  bool           // when true, prependSummary includes the header even if GlobalViewport still reports active -- set around the final pre-Deactivate render, whose whole point is baking the summary into the scrollback dump

	dockerClient daemonClient // Docker client for layer inspection and container health

	// Container health, shown after a service row's action. health[svc][container] is
	// Docker's state (starting/healthy/unhealthy), absent until known and for a container
	// with no healthcheck; serviceHealth combines a service's containers.
	health         map[string]map[string]string
	healthChecked  map[string]string    // container → its service, for containers this run tracks
	healthWG       sync.WaitGroup       // pending health inspects
	healthStop     func()               // ends the health event watch; nil when none runs
	healthWaitDone bool                 // the end-of-run wait for first check results ran out
	healthCmd      map[string]string    // svc → its healthcheck's command, shown on its healthcheck line
	healthOutput   map[string]string    // container → its last health check's output, shown while unhealthy
	lastStart      time.Time            // when the run last started a container, for the wait before looking for crashes
	statusRunning  map[string][]string  // -c status: service → its running containers, whose health it tracks (beginStatus)
	statusChecked  bool                 // -c status: its checks are done (finishStatusChecks); finished is set before them
	registryAuth   func(string) string  // -c status: an image's encoded registry auth, as a pull would send it ("" for none)
	imageUpdates   map[string]string    // -c status: image → the registry's digest for its tag, when it differs from the one pulled
	updateErrs     map[string]string    // -c status: image → why its registry couldn't be asked
	updateMeta     map[string]imageMeta // -c status: image → the version and date of its update (updateMeta)
	updateWG       sync.WaitGroup       // -c status: the update checks still running (checkImageUpdates)
	crashStop      func()               // ends the watch for containers restarting; nil when none runs
	depsSettled    bool                 // the run and its end-of-run checks are over: the dependency lines collapse to the ones with a problem
	downLogs       map[string]*downLog  // service → state and log lines of a container that went down, or a dependency that failed its condition

	// Dependencies, listed under each service row. dependsOn[svc] is its depends_on
	// entries; containerStarted[svc] marks a container this run reported running; preRun
	// [svc] is the state before the run of a container the run may not touch.
	dependsOn        map[string][]serviceDep
	containerStarted map[string]bool
	preRun           map[string]string

	// servicePorts[svc] is each project service's published ports; portConflict the
	// port a service couldn't bind when the run failed on one, and predicted[svc] the
	// conflicts found for svc before the run, for the ports lines.
	servicePorts map[string][]types.ServicePortConfig
	portConflict *portConflict
	predicted    map[string][]predictedConflict

	// buildLevel and buildW are the verbosity level and width of the frame being built
	// (buildLines).
	buildLevel int
	buildW     int

	// Container mode, for docker start, stop or restart by container name
	// (ContainerVerbDisplay): containerVerb is the docker command the heading names;
	// containers the containers it acts on, by name, with containerPreRun[name] one's
	// state before the run and containerDetail[name] the -v line naming what runs it
	// (its service, or another project); containerSeen those reported on.
	containerVerb   string
	containers      []string
	containerPreRun map[string]string
	containerDetail map[string][2]string
	containerSeen   []string

	// preRunImage[svc] is the image ID svc's container ran before the run; prevMeta
	// [svc] that image's details when it differs from the one on disk (which a
	// recreate moves the container onto), and prevGone[svc] when that image is gone.
	preRunImage map[string]string
	prevMeta    map[string]imageMeta
	prevGone    map[string]bool

	// Pre-flight layer data (populated before pull starts via ImageInspect on local images).
	// imageLayerDiffIDs[imgRef] = ordered RootFS.Layers sha256s from pre-flight inspect.
	// diffIDImageCount[sha256]  = number of images that contain this layer (for sharing).
	// diffIDGroupNum[sha256]    = badge group number (1-based); 0 = unique.
	imageLayerDiffIDs map[string][]string // imgRef → ordered sha256 DiffIDs
	diffIDImageCount  map[string]int      // sha256 → count of images containing it
	diffIDGroupNum    map[string]int      // sha256 → sharing group number (assigned in first-seen order)
	localDiffIDs      map[string]bool     // sha256 DiffIDs of every image on disk before the pull; read only after waitDiskScan
	diskScanDone      chan struct{}       // closed when the disk scan that fills localDiffIDs finishes; nil when none ran
	containerdStore   bool                // daemon uses the containerd image store; read only after waitDiskScan

	// Downloaded layer identity. Layer tasks are keyed by the pull-event rawID during the
	// pull: the download belongs to the image being pulled, whose layers may differ from
	// the copy on disk (an update), so it can't be placed on the pre-flight DiffIDs. rawIDs
	// are NOT stable across images for the same layer, so we record each image's rawID
	// arrival order, then AFTER the image finishes pulling we inspect it (now on disk) to
	// get its RootFS DiffIDs and positionally remap each rawID task to its sha256 DiffID —
	// unifying identity so shared layers collapse onto one sha task and badges/counts work.
	imagePullOrder map[string][]string // imgRef → rawIDs in first-seen pull order

	// Image details for the info lines under an image: from the inspect before the pull
	// (the copy on disk) and the one after it (the image pulled).
	imageMetaBefore map[string]imageMeta
	imageMetaAfter  map[string]imageMeta
	// imageUnknown marks images whose inspect failed for a reason other than not
	// being on disk.
	imageUnknown map[string]bool

	// Links for versions on the info lines, found by background checks: versionLinks
	// [versionKey] is the link a check found; versionChecked marks the checks started;
	// digestVersions[digest] is the version a Docker Hub tag sharing the digest gives an
	// image whose labels gave no version, or one with no release or tag.
	// The project's models (models[name] is the model it runs, modelSettings[name] the
	// settings it gives it, modelSettingsBefore[name] those the runner held before the
	// run, when read), the models each service uses, the ones compose reported on, in
	// order, and which of them it pulled; the orphan containers it stopped or removed,
	// by name.
	models              map[string]string
	modelSettings       map[string]modelSettings
	modelSettingsBefore map[string]modelSettings
	serviceModels       map[string][]serviceModel
	modelIDs            []string
	modelPulled         map[string]bool
	modelsOnDisk        map[string]bool // -c status: the model references the runner has pulled (statusModelWord)
	modelsUnknown       bool            // -c status: the runner couldn't be asked, so whether each model is pulled is unknown
	orphanIDs           []string

	versionLinks   map[string]string
	versionChecked map[string]bool
	digestVersions map[string]string
	linkWG         sync.WaitGroup
	rawIDSeen      map[string]bool // imgRef+":"+rawID → already recorded in order

	// Post-pull inspect (for images not already local at start, or to confirm).
	inspectWG       sync.WaitGroup
	inspectedImages map[string]bool
}

// NewConsoleEventProcessor creates a themed live-updating EventProcessor for TTY output.
// imageServices maps image name (e.g. "lscr.io/linuxserver/plex:latest") to the list of
// service names that use it, so service headers can be shown before lifecycle events arrive.
// imageOrder is the stable key order for imageServices (caller must provide sorted/deterministic order).
func NewConsoleEventProcessor(logCtx context.Context, out io.Writer, command string, imageServices map[string][]string, imageOrder []string, containerToService map[string]string, projectName string, asciiMode bool, verbosity int, staticOut bool, updateFn func([]string), dockerClient daemonClient) api.EventProcessor {
	return &consoleEventProcessor{
		out:                out,
		logCtx:             logCtx,
		doneCh:             make(chan struct{}, 1),
		tasks:              make(map[string]*consoleTask),
		command:            command,
		imageServices:      imageServices,
		imageOrder:         imageOrder,
		containerToService: containerToService,
		projectName:        projectName,
		unknownContainers:  make(map[string]string),
		// Also gate on console.IsTUIEnabled() directly, not just updateFn != nil:
		// a caller that forgets to thread the TUI writer through context (and so
		// never sets updateFn) would otherwise fall through to the raw-ANSI
		// direct-terminal-write path below while the TUI's alt-screen owns the
		// real cursor, leaving a stray animating glyph stuck at a fixed
		// terminal position that survives redraws.
		noViewport:        updateFn != nil || console.IsTUIEnabled(),
		updateFn:          updateFn,
		asciiMode:         asciiMode,
		verbosity:         verbosity,
		staticOut:         staticOut,
		startTime:         time.Now(),
		dockerClient:      dockerClient,
		imageLayerDiffIDs: make(map[string][]string),
		diffIDImageCount:  make(map[string]int),
		diffIDGroupNum:    make(map[string]int),
		inspectedImages:   make(map[string]bool),
		imagePullOrder:    make(map[string][]string),
		imageMetaBefore:   make(map[string]imageMeta),
		imageUnknown:      make(map[string]bool),
		imageMetaAfter:    make(map[string]imageMeta),
		modelPulled:       make(map[string]bool),
		versionLinks:      make(map[string]string),
		versionChecked:    make(map[string]bool),
		digestVersions:    make(map[string]string),
		rawIDSeen:         make(map[string]bool),
		health:            make(map[string]map[string]string),
		healthChecked:     make(map[string]string),
		containerStarted:  make(map[string]bool),
		healthCmd:         make(map[string]string),
		healthOutput:      make(map[string]string),
	}
}

func (p *consoleEventProcessor) Start(ctx context.Context, operation string) {
	p.ctx = ctx
	p.operation = operation

	// Pre-flight: inspect all images to get RootFS DiffIDs before pull events arrive.
	p.preflight(ctx)
	if p.command == statusCommand {
		p.beginStatus()
	}

	// Static mode (redirected stdout, no TTY/TUI): no live rendering or ticker — events are
	// processed silently and the final lines are emitted once in Done.
	if p.staticOut {
		p.startHealthWatch(ctx)
		if p.command == statusCommand {
			p.checkImageUpdates()
		}
		return
	}

	// Activate the viewport now — enters alt screen pre-filled with recent history.
	if !p.noViewport {
		if vp := console.GlobalViewport; vp != nil {
			vp.Activate()
		}
	}

	// Summary line is built dynamically each render so network count updates as events arrive.
	// Set a placeholder now for the CLI viewport header path; elsewhere, and in a table,
	// the rendered lines carry the summary.
	if !p.noViewport && !p.table {
		if vp := console.GlobalViewport; vp != nil && vp.IsActive() {
			vp.SetHeader(p.withSummaryTimer(p.buildSummaryLine()))
		}
	}

	// Pre-print placeholder lines so render() can overwrite in-place.
	// Skip when the global viewport is active or running in noViewport mode.
	if !p.noViewport {
		termW := goterm.Width()
		if termW <= 0 {
			termW = 80
		}
		vpActive := func() bool { vp := console.GlobalViewport; return vp != nil && vp.IsActive() }()
		if !vpActive {
			initialLines := p.buildLines(termW, p.verbosity)
			if len(initialLines) > 0 {
				for range initialLines {
					fmt.Fprintln(p.out)
				}
				p.numLines = len(initialLines)
				p.started = true
			}
		}
	}

	// The health watch writes under p.mtx, so it starts after the unlocked first render.
	p.startHealthWatch(ctx)
	p.startCrashWatch(ctx)
	if p.command == statusCommand {
		p.checkImageUpdates()
	}

	tickInterval := time.Duration(console.SpinnerSpeedFor(console.ConnTypeFromContext(ctx))) * time.Millisecond
	if tickInterval <= 0 {
		tickInterval = 100 * time.Millisecond
	}
	p.ticker = time.NewTicker(tickInterval)
	go func() {
		for {
			select {
			case <-ctx.Done():
				p.ticker.Stop()
				return
			case <-p.doneCh:
				return
			case <-p.ticker.C:
				p.render()
			}
		}
	}()
}

// finalizeActiveTasks synthesizes a Done event for any service task still in an
// active (non-completed) state when the SDK call returns. Some commands (e.g.
// restart) never emit a final status event per service, so without this they
// would remain stuck showing "Restarting" in the final render. When the call
// failed, every task still in progress, of any kind (e.g. a pull another row's
// failure cut short), ends Interrupted instead.
func (p *consoleEventProcessor) finalizeActiveTasks() {
	if !p.succeeded {
		now := time.Now()
		for _, t := range p.tasks {
			if !t.completed() {
				t.text, t.status, t.interrupted = interruptedText, api.Warning, true
				t.endTime = now
				if t.working {
					t.markWork(api.Warning)
				}
			}
		}
		return
	}
	finals := serviceFinalStatuses(p.command)
	if len(finals) == 0 {
		return
	}
	finalText := finals[0]
	for _, id := range p.serviceIDs {
		t := p.tasks[id]
		if t != nil && !t.completed() && t.status != api.Error && t.status != api.Warning {
			t.text = p.restartWord(id, finalText)
			t.status = api.Done
			t.endTime = time.Now()
			if t.working {
				t.markWork(api.Done)
			}
		}
	}
}

// Done is called once the operation finishes; success is false when it failed or
// was cancelled.
func (p *consoleEventProcessor) Done(_ string, success bool) {
	// Synthesize final status for any service still in an active state.
	// Some SDK operations (e.g. restart) never emit a per-service Done event.
	p.mtx.Lock()
	p.finished = true
	p.succeeded = success
	p.finalizeActiveTasks()
	p.mtx.Unlock()

	// Static mode (redirected stdout): no ticker/viewport was started. Wait for post-pull
	// inspects, then emit the fully rendered output once to out, plus the log summary.
	if p.staticOut {
		p.inspectWG.Wait()
		p.waitVersionLinks()
		p.waitUpdateChecks()
		p.waitForHealth()
		p.waitForStartedToSettle()
		p.checkServicesDown()
		p.findStatusPortConflict()
		p.finishStatusChecks()
		p.settleDependencies()
		p.stopHealthWatch()
		p.mtx.Lock()
		termW := goterm.Width()
		if termW <= 0 {
			termW = 80
		}
		lines := p.buildLines(termW, p.verbosity)
		p.mtx.Unlock()
		for _, line := range lines {
			fmt.Fprintln(p.out, console.ToProfile(semstyle.ToANSI(line)))
		}
		p.logSummary()
		return
	}

	// Wait for first health check results while the display still updates.
	p.waitForHealth()
	// Wait for all post-pull ImageInspect goroutines (which remap layer task IDs to their
	// sha256 DiffIDs) and the version links to complete before the final render.
	// inspectWG.Wait establishes a happens-before edge for their writes, so no extra lock
	// barrier is needed. They come before the wait for started containers to settle, whose
	// clock runs from the last start, so the two overlap.
	p.inspectWG.Wait()
	p.waitVersionLinks()
	p.waitUpdateChecks()
	p.waitForStartedToSettle()
	p.stopCrashWatch() // the final check below drops what is no longer down
	p.checkServicesDown()
	p.findStatusPortConflict()
	p.finishStatusChecks()
	p.settleDependencies()

	// Stop the ticker goroutine.
	p.doneCh <- struct{}{}
	p.mtx.Lock()
	if p.ticker != nil {
		p.ticker.Stop()
	}
	p.mtx.Unlock()

	p.stopHealthWatch()
	p.render()

	// Deactivate the viewport first — leaves alt screen, dumps history to main screen.
	// logSummary must run after so buildLines sees the viewport as inactive and
	// prependSummary includes the summary header the same way in all paths.
	if !p.noViewport {
		if vp := console.GlobalViewport; vp != nil {
			// Prepend the summary to lastComposeLines so it appears in the scrollback
			// dump. The live header was shown via SetHeader; now bake it into the lines.
			// The viewport hasn't been Deactivate()'d yet at this point (that happens
			// below, using these lines), so it still reports IsActive() -- forceSummary
			// overrides prependSummary's live-mode skip for this one render.
			termW := goterm.Width()
			if termW <= 0 {
				termW = 80
			}
			// Built under p.mtx, as every render is, so a late event can't change a row
			// partway through and leave this last frame disagreeing with itself.
			p.mtx.Lock()
			p.forceSummary = true
			rawLines := p.buildLines(termW, p.verbosity)
			p.forceSummary = false
			p.mtx.Unlock()
			finalLines := make([]string, len(rawLines))
			for i, l := range rawLines {
				finalLines[i] = semstyle.ToANSI(l)
			}
			vp.UpdateLines(finalLines)
			vp.Deactivate()
		}
	}

	p.logSummary()
}

func (p *consoleEventProcessor) On(events ...api.Resource) {
	p.mtx.Lock()
	defer p.mtx.Unlock()
	for _, e := range events {
		if e.ID == api.ResourceCompose {
			continue
		}
		p.upsert(e)
	}
}

func (p *consoleEventProcessor) upsert(e api.Resource) {
	if name, ok := strings.CutPrefix(e.ID, jobEventPrefix); ok {
		p.upsertJob(name, e)
		return
	}
	if _, ok := p.models[e.ID]; ok && e.ParentID == "" {
		p.upsertModel(e.ID, e) // a model's events carry its name alone
		return
	}
	// Normalise SDK-prefixed IDs so they match project service/image names
	isNetwork := strings.HasPrefix(e.ID, "Network ")
	isVolume := strings.HasPrefix(e.ID, "Volume ")
	id := strings.TrimPrefix(e.ID, "Container ")
	id = strings.TrimPrefix(id, "Image ")
	id = strings.TrimPrefix(id, "Network ")
	id = strings.TrimPrefix(id, "Volume ")
	parentID := strings.TrimPrefix(e.ParentID, "Container ")
	parentID = strings.TrimPrefix(parentID, "Image ")
	parentID = strings.TrimPrefix(parentID, "Network ")
	parentID = strings.TrimPrefix(parentID, "Volume ")

	containerName := id // a container event's ID before it becomes a service name
	if p.runJob != "" && strings.HasPrefix(containerName, p.projectName+api.Separator+p.runJob+api.Separator+"run"+api.Separator) {
		return // the one-off container a job runs in on an engine without jobs: the job's row shows it
	}
	if strings.HasPrefix(containerName, "job-"+p.projectName+".") {
		return // a job's run container, named by the engine: its job's row covers it
	}
	id = p.serviceForContainer(id)
	if p.containerVerb != "" && strings.HasPrefix(e.ID, "Container ") && parentID == "" && !p.isKnownServiceName(id) {
		p.upsertKindRow(containerTaskID(containerName), containerName, &p.containerSeen, e)
		return
	}
	if strings.HasPrefix(e.ID, "Container ") && parentID == "" && !p.isKnownServiceName(id) && !contains(p.imageIDs, id) && isOrphanEvent(e) {
		p.upsertKindRow(orphanTaskID(containerName), containerName, &p.orphanIDs, e)
		return
	}

	isServiceEvent := parentID == "" && !isNetwork && !isVolume && p.isKnownServiceName(id)
	if isServiceEvent && startsContainer(e.Text) {
		p.containerStarted[id] = true
		p.checkHealth(id, containerName)
	}
	if isServiceEvent && e.Status == api.Done && (e.Text == api.StatusStarted || e.Text == api.StatusRestarted || e.Text == "Recreated") {
		p.lastStart = time.Now() // a container this run started: it may yet crash
	}
	if isServiceEvent && e.Status == api.Done && (e.Text == api.StatusCreated || e.Text == api.StatusStarted || e.Text == "Recreated") {
		// Brought up: its info lines show the version it now runs, so check its link.
		if img := p.imageForService(id); img != "" {
			if m, ok := p.imageMetaAfter[img]; ok {
				p.checkVersionLink(img, m)
			} else if m, ok := p.imageMetaBefore[img]; ok {
				p.checkVersionLink(img, m)
			}
		}
	}

	// Compose's Waiting and Healthy come from waiting on a dependency, and its Healthy
	// also covers a running container with no healthcheck. Health shows on the row's
	// healthcheck line instead, so they keep the row's action; a row with none is Running.
	if isServiceEvent && (e.Text == api.StatusWaiting || e.Text == api.StatusHealthy) {
		if t := p.tasks[id]; t != nil && t.text != "" {
			return
		}
		e.Text, e.Status = api.StatusRunning, api.Done
	}

	// Outside "start", Starting/Started don't replace a status the row should keep:
	// Recreated and Running rows keep theirs (a recreated row's start still counts as
	// its work). A row with no events yet, such as an existing container up starts,
	// and a row that was just Created take them.
	if p.command != "start" && (e.Text == api.StatusStarted || e.Text == api.StatusStarting) {
		if t := p.tasks[id]; t != nil && t.text != api.StatusCreated && t.text != api.StatusStarting {
			if t.text == "Recreated" {
				t.markWork(e.Status)
			}
			return
		}
	}

	// If this is a top-level container event that still doesn't match any known
	// service or image, assign it a stable numbered "<Unknown N>" id so it's
	// visible rather than silently dropped. Each distinct raw name gets its own slot.
	if !isNetwork && parentID == "" && isServiceStatus(e.Text) && !p.isKnownServiceName(id) && !contains(p.imageIDs, id) {
		if assigned, ok := p.unknownContainers[id]; ok {
			id = assigned
		} else {
			p.unknownCount++
			assigned = fmt.Sprintf("<Unknown%d>", p.unknownCount)
			p.unknownContainers[id] = assigned
			id = assigned
		}
	}

	// A layer event is a download for the image being pulled. Record its rawID's first-seen
	// position for this image so the post-pull inspect can remap it to its sha256 DiffID.
	if parentID != "" {
		seenKey := parentID + ":" + id
		if !p.rawIDSeen[seenKey] {
			p.rawIDSeen[seenKey] = true
			p.imagePullOrder[parentID] = append(p.imagePullOrder[parentID], id)
		}
	}

	t, exists := p.tasks[id]
	if !exists {
		t = &consoleTask{
			id:        id,
			parentID:  parentID,
			startTime: time.Now(),
		}
		p.tasks[id] = t
		p.ids = append(p.ids, id)

		if e.ParentID == "" {
			if isNetwork {
				p.networkIDs = append(p.networkIDs, id)
			} else if isVolume {
				p.volumeIDs = append(p.volumeIDs, id)
			} else if (isServiceStatus(e.Text) || e.Status == api.Error && p.isKnownServiceName(id)) && !looksLikeImageName(id) {
				p.serviceIDs = append(p.serviceIDs, id)
			} else {
				p.imageIDs = append(p.imageIDs, id)
			}
		}
		// layer tasks (ParentID != "") are rendered as children — no separate list needed
	}

	// Update task state.
	// Text/status always reflect the latest event — a shared layer may legitimately move
	// through phases again for another image. But progress (sizes/bar) is NEVER cleared:
	// total/current/percent only ever advance, so a sizeless re-pull event from a second
	// image can't blank a row that already showed download progress.
	if e.Status == api.Error {
		// The SDK puts an error's message in Text, or "Error" in Text and the message
		// in Details; the row shows a short status and the message goes under it.
		t.message = e.Text
		if t.message == "" || t.message == "Error" {
			t.message = e.Details
		}
		t.message = stripControl(t.message)
		status := e.Status
		switch {
		case isServiceEvent && p.ownConditionUnmet(id, t.message):
			t.text, t.conditionErr = notStartedText, true
		case isInterruption(t.message):
			// Given up because another row failed or compose stopped early (including a
			// "not started: …" wait cut short): a warning, so the failure stands out.
			t.text, t.interrupted, status = interruptedText, true, api.Warning
		case t.healthErr:
		case isServiceEvent && isHealthFailure(t.message) && t.text != "" && t.text != api.StatusError:
			t.healthErr, t.prevStatus = true, t.status
		case strings.Contains(t.message, "is unhealthy"):
			t.text = "Unhealthy"
		default:
			t.text = api.StatusError
		}
		t.status = status
		t.markWork(status)
		p.settleHealthErr(t)
	} else if isServiceEvent && strings.HasPrefix(e.Text, skippedText+": optional dependency "+strconv.Quote(id)+" failed to start") {
		// compose reports an optional dependency's failure on the dependency's own
		// containers; this row stays as it was, and its dependents' needs lines show it.
	} else if e.Text != "" {
		text := stripControl(e.Text)
		t.text, t.interrupted = text, false
		if isServiceEvent {
			t.text = p.restartWord(id, text)
		}
		// A Skipped event carries its reason in its text (progress.Skipped); the row
		// shows Skipped and the reason goes under it.
		if reason, ok := strings.CutPrefix(e.Text, skippedText+": "); ok {
			t.text, t.message = skippedText, stripControl(reason)
		}
		t.status = e.Status
		t.markWork(e.Status)
	}
	if e.Total > t.total {
		t.total = e.Total
	}
	if e.Current > t.current {
		t.current = e.Current
	}
	if e.Percent > t.percent {
		t.percent = e.Percent
	}
	if t.completed() && t.endTime.IsZero() {
		t.endTime = time.Now()
	}

	// Post-pull inspect, to place the image's downloads on its real layers.
	if t.completed() && contains(p.imageIDs, id) && p.dockerClient != nil && !p.inspectedImages[id] {
		p.inspectedImages[id] = true
		p.inspectWG.Add(1)
		go func(imgRef string) {
			defer p.inspectWG.Done()
			info, err := p.dockerClient.ImageInspect(context.Background(), imgRef)
			if err != nil {
				return
			}
			p.waitDiskScan()
			p.mtx.Lock()
			p.imageMetaAfter[imgRef] = metaFromInspect(info.InspectResponse)
			p.checkShownVersionLinks(imgRef)
			p.applyInspectResult(imgRef, info.RootFS.Layers)
			p.mtx.Unlock()
		}(id)
	}

	// Reclassify: if a top-level task initially looked like an image but later
	// receives a service lifecycle status, move it to serviceIDs.
	if !isNetwork && e.ParentID == "" && isServiceStatus(e.Text) && contains(p.imageIDs, id) {
		p.imageIDs = remove(p.imageIDs, id)
		if !contains(p.serviceIDs, id) {
			p.serviceIDs = append(p.serviceIDs, id)
		}
	}
}

// renderWidth returns the width to size output against: the active TUI viewport's
// content width (program box or console panel) when one is reporting, else the raw
// terminal width. This keeps proportional bars inside the viewport instead of the tty.
func (p *consoleEventProcessor) renderWidth() int {
	return outputWidth()
}

// outputWidth returns the width compose output has: the TUI output pane's when there
// is one, else the terminal's, else 80.
func outputWidth() int {
	if console.OutputContentWidthFn != nil {
		if w := console.OutputContentWidthFn(); w > 0 {
			return w
		}
	}
	w := goterm.Width()
	if w <= 0 {
		w = 80
	}
	return w
}

func (p *consoleEventProcessor) render() {
	if p.staticOut {
		return // static mode renders once in Done, never live
	}
	termW := p.renderWidth()
	termH := goterm.Height()
	if termH <= 0 {
		termH = 24
	}

	p.mtx.Lock()
	defer p.mtx.Unlock()

	if p.asciiMode {
		p.spinnerFrame = (p.spinnerFrame + 1) % len(asciiSpinnerFrames)
	} else {
		p.spinnerFrame = (p.spinnerFrame + 1) % len(spinnerFrames)
	}
	lines := p.buildLines(termW, p.verbosity)
	if len(lines) == 0 {
		return
	}

	// When the global viewport is present, delegate rendering to it.
	// If it exists but isn't active yet (Activate() is called from Start() which
	// fires just before the first tick), skip this render and wait for next tick.
	if !p.noViewport {
		if vp := console.GlobalViewport; vp != nil {
			if vp.IsActive() {
				if !p.table { // a table's lines carry its summary as their heading rows
					vp.SetHeader(semstyle.ToANSI(p.withSummaryTimer(p.buildSummaryLine())))
				}
				ansiLines := make([]string, len(lines))
				for i, l := range lines {
					ansiLines[i] = semstyle.ToANSI(l)
				}
				vp.UpdateLines(ansiLines)
				p.started = true
				p.numLines = len(lines)
			}
			return
		}
	}

	// noViewport (program box) mode: call updateFn to replace lines in the TUI
	// viewport. Sends raw tag strings, not pre-rendered ANSI -- updateFn (see
	// console.ReplaceOutputFuncFromContext/ReplaceOutputLinesFn) ultimately
	// reaches ProgramBoxModel's pbRenderFn, which renders each line itself
	// from inside that session's own properly tint/profile-scoped Update()
	// call. Rendering here instead would read semstyle's global profile from
	// this ticker goroutine, unscoped to any particular session, racing
	// against every other concurrently rendering session.
	if p.noViewport {
		if p.updateFn != nil && !slices.Equal(lines, p.lastSentLines) {
			p.updateFn(lines)
			p.lastSentLines = lines
		}
		return
	}

	if !p.started {
		// First render: print blank placeholder lines so subsequent renders
		// have lines to move the cursor up into.
		for range lines {
			fmt.Fprintln(p.out)
		}
		p.numLines = len(lines)
		p.started = true
	}

	// Build the entire redraw as a single buffer to avoid partial flushes
	// between cursor movement and content (which causes visible tearing).
	var buf strings.Builder

	// Hide cursor, move up to start of previously rendered block, go to column 0
	buf.WriteString("\033[?25l") // hide cursor
	if p.numLines > 0 {
		fmt.Fprintf(&buf, "\033[%dA", p.numLines) // cursor up N lines
	}
	buf.WriteString("\r") // column 0

	rendered := 0
	for _, line := range lines {
		buf.WriteString(padOrTrunc(line, termW))
		buf.WriteString("\033[K\n") // erase to end of line, then newline
		rendered++
	}
	// Blank out leftover lines from a previous larger render
	for i := rendered; i < p.numLines; i++ {
		buf.WriteString(strutil.Repeat(" ", termW))
		buf.WriteString("\033[K\n")
		rendered++
	}

	buf.WriteString("\033[?25h") // show cursor
	fmt.Fprint(p.out, console.ToProfile(buf.String()))
	p.numLines = len(lines)
	_ = termH
}

// preflight calls ImageInspect on all known images concurrently before the pull starts,
// populating imageLayerDiffIDs, diffIDImageCount, and diffIDGroupNum so layer rows and
// sharing badges are available from the first render.
func (p *consoleEventProcessor) preflight(ctx context.Context) {
	if p.dockerClient == nil {
		return
	}
	type result struct {
		imgRef  string
		layers  []string
		meta    imageMeta
		found   bool
		unknown bool
	}
	ch := make(chan result, len(p.imageOrder))
	for _, imgRef := range p.imageOrder {
		go func(ref string) {
			info, err := p.dockerClient.ImageInspect(ctx, ref)
			if err != nil {
				ch <- result{imgRef: ref, unknown: !errdefs.IsNotFound(err)}
				return
			}
			ch <- result{ref, info.RootFS.Layers, metaFromInspect(info.InspectResponse), true, false}
		}(imgRef)
	}
	for range p.imageOrder {
		r := <-ch
		if r.unknown {
			p.imageUnknown[r.imgRef] = true
		}
		if r.found {
			p.imageMetaBefore[r.imgRef] = r.meta
		}
		if len(r.layers) > 0 {
			p.imageLayerDiffIDs[r.imgRef] = r.layers
			for _, sha := range r.layers {
				p.diffIDImageCount[sha]++
			}
		}
	}
	p.inspectPreviousImages(ctx)
	for _, imgRef := range p.imageOrder {
		p.checkShownVersionLinks(imgRef)
	}
	// Assign group numbers to shared DiffIDs in imageOrder × layer order.
	nextGroup := 1
	for _, imgRef := range p.imageOrder {
		for _, sha := range p.imageLayerDiffIDs[imgRef] {
			if p.diffIDImageCount[sha] > 1 {
				if _, seen := p.diffIDGroupNum[sha]; !seen {
					p.diffIDGroupNum[sha] = nextGroup
					nextGroup++
				}
			}
		}
	}
	// Pre-populate layer tasks from DiffIDs so rows appear before pull events arrive.
	// Keyed by sha256 — no parentID needed; display iterates imageLayerDiffIDs per image.
	// Default to Already exists/Done — safe assumption since layer updates always apply.
	for _, imgRef := range p.imageOrder {
		for _, sha := range p.imageLayerDiffIDs[imgRef] {
			if _, exists := p.tasks[sha]; !exists {
				p.tasks[sha] = &consoleTask{
					id:        sha,
					startTime: time.Now(),
					text:      "Already exists",
					status:    api.Done,
					percent:   100,
				}
				p.ids = append(p.ids, sha)
			}
		}
	}
	if commandMayPull(p.command) {
		p.startDiskScan(ctx)
	}
}

// commandMayPull reports whether command can pull images.
func commandMayPull(command string) bool {
	switch command {
	case "down", "rm", "stop", "kill", "pause", "unpause", "restart", "start":
		return false
	}
	return true
}

// diskLayerInspects bounds the concurrent inspects in the disk scan, and
// diskLayerTimeout the whole scan, so a stalled daemon can't hold up the pull.
const (
	diskLayerInspects = 8
	diskLayerTimeout  = 5 * time.Second
)

// startDiskScan collects the DiffIDs of every image on disk into localDiffIDs, so a
// pulled image can tell which of its layers needed no download. The image list is read
// before returning, ahead of the pull; the inspects run in the background, and
// waitDiskScan blocks until they finish.
func (p *consoleEventProcessor) startDiskScan(ctx context.Context) {
	done := make(chan struct{})
	p.diskScanDone = done
	ctx, cancel := context.WithTimeout(ctx, diskLayerTimeout)
	list, err := p.dockerClient.ImageList(ctx, dockerclient.ImageListOptions{All: true})
	if err != nil {
		cancel()
		close(done)
		return
	}
	go func() {
		defer close(done)
		defer cancel()
		if info, err := p.dockerClient.Info(ctx, dockerclient.InfoOptions{}); err == nil {
			p.containerdStore = usesContainerdStore(info.Info.DriverStatus)
		}
		var (
			mu  sync.Mutex
			wg  sync.WaitGroup
			sem = make(chan struct{}, diskLayerInspects)
		)
		layers := make(map[string]bool)
		for _, img := range list.Items {
			wg.Add(1)
			sem <- struct{}{}
			go func(id string) {
				defer wg.Done()
				defer func() { <-sem }()
				info, err := p.dockerClient.ImageInspect(ctx, id)
				if err != nil {
					return
				}
				mu.Lock()
				for _, sha := range info.RootFS.Layers {
					layers[sha] = true
				}
				mu.Unlock()
			}(img.ID)
		}
		wg.Wait()
		p.localDiffIDs = layers
	}()
}

// usesContainerdStore reports whether a daemon's storage driver status names the
// containerd snapshotter, as `docker info` shows for the containerd image store.
func usesContainerdStore(driverStatus [][2]string) bool {
	for _, kv := range driverStatus {
		if kv[0] == "driver-type" && strings.HasPrefix(kv[1], "io.containerd.snapshotter") {
			return true
		}
	}
	return false
}

// waitDiskScan blocks until the disk scan, if one started, has finished. Reads of
// localDiffIDs must follow it.
func (p *consoleEventProcessor) waitDiskScan() {
	if p.diskScanDone != nil {
		<-p.diskScanDone
	}
}

// applyInspectResult runs after an image finishes pulling (it's now on disk). It replaces
// the image's layer list with the pulled image's and positionally remaps its rawID-keyed
// download tasks to their sha256 DiffIDs, unifying identity so shared layers collapse onto
// one sha task. This is how dup badges/counts work across images: rawIDs differ per image
// for the same layer, but DiffIDs match. When the downloads can't be matched to layers
// one-to-one, they stay as their own rows rather than land on the wrong layers.
func (p *consoleEventProcessor) applyInspectResult(imgRef string, layers []string) {
	if len(layers) == 0 {
		return
	}

	// Downloads still keyed by rawID; one another image already remapped has no task left.
	var order []string
	for _, rawID := range p.imagePullOrder[imgRef] {
		if p.tasks[rawID] != nil {
			order = append(order, rawID)
		}
	}

	// Alignment: the SDK drops "Already exists" events for cached layers, so `order` (the
	// rawIDs we actually saw download) only contains this image's NON-cached layers, while
	// `layers` is the full RootFS DiffID list. A cached layer either already has a sha task
	// (from pre-flight, this image's or another's) or was on disk before the pull
	// (localDiffIDs). The downloaded rawIDs map, in order, to the remaining DiffIDs. A layer
	// listed twice in RootFS is one slot, so two downloads can't land on one task.
	var downloadSlots []string // DiffIDs (sha) neither owned nor on disk — these were downloaded
	for _, sha := range layers {
		if _, ok := p.tasks[sha]; !ok && !p.localDiffIDs[sha] && !slices.Contains(downloadSlots, sha) {
			downloadSlots = append(downloadSlots, sha)
		}
	}

	// Position identifies a download's layer only on the graphdriver store with matching
	// counts. The containerd store also reports manifest and config blobs, in no fixed
	// order; counts that differ mean a cached layer went unrecognised (an incomplete disk
	// scan, or a layer another image registered mid-pull). Otherwise list only the layers
	// known to need no download, and keep the downloads as their own rows.
	if p.containerdStore || len(downloadSlots) != len(order) {
		var known []string
		for _, sha := range layers {
			if !slices.Contains(downloadSlots, sha) {
				known = append(known, sha)
			}
		}
		p.imageLayerDiffIDs[imgRef] = known
		p.addCachedLayerTasks(known)
		p.recomputeDiffIDSharing()
		return
	}

	p.imageLayerDiffIDs[imgRef] = layers
	delete(p.imagePullOrder, imgRef)
	for i, rawID := range order {
		sha := downloadSlots[i]
		rawTask := p.tasks[rawID]
		// Rekey the downloaded rawID task in place to its sha DiffID.
		rawTask.id = sha
		delete(p.tasks, rawID)
		p.tasks[sha] = rawTask
		for j, x := range p.ids {
			if x == rawID {
				p.ids[j] = sha
				break
			}
		}
		// Another image keeping this shared download as its own row follows it to its layer.
		for other, rawIDs := range p.imagePullOrder {
			if i := slices.Index(rawIDs, rawID); i >= 0 {
				p.imagePullOrder[other][i] = sha
			}
		}
	}

	p.addCachedLayerTasks(layers)

	// Recompute sharing counts + badge group numbers from unified sha identity.
	p.recomputeDiffIDSharing()
}

// addCachedLayerTasks gives each layer with no task an "Already exists" one: by now it
// needed no download.
func (p *consoleEventProcessor) addCachedLayerTasks(layers []string) {
	for _, sha := range layers {
		if _, ok := p.tasks[sha]; !ok {
			p.tasks[sha] = &consoleTask{
				id:        sha,
				startTime: time.Now(),
				text:      "Already exists",
				status:    api.Done,
				percent:   100,
			}
			p.ids = append(p.ids, sha)
		}
	}
}

// recomputeDiffIDSharing rebuilds diffIDImageCount and diffIDGroupNum from imageLayerDiffIDs,
// so dup counts and badge numbers reflect all images currently known (warm + remapped cold).
func (p *consoleEventProcessor) recomputeDiffIDSharing() {
	p.diffIDImageCount = make(map[string]int)
	for _, imgRef := range p.imageOrder {
		for _, sha := range p.imageLayerDiffIDs[imgRef] {
			p.diffIDImageCount[sha]++
		}
	}
	p.diffIDGroupNum = make(map[string]int)
	nextGroup := 1
	for _, imgRef := range p.imageOrder {
		for _, sha := range p.imageLayerDiffIDs[imgRef] {
			if p.diffIDImageCount[sha] > 1 {
				if _, seen := p.diffIDGroupNum[sha]; !seen {
					p.diffIDGroupNum[sha] = nextGroup
					nextGroup++
				}
			}
		}
	}
}

func remove(s []string, v string) []string {
	out := s[:0]
	for _, x := range s {
		if x != v {
			out = append(out, x)
		}
	}
	return out
}
