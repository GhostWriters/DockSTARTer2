package compose

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/GhostWriters/semstyle"
	"github.com/compose-spec/compose-go/v2/types"
	"github.com/docker/compose/v5/pkg/api"

	"DockSTARTer2/internal/dockerlayout"
	"DockSTARTer2/internal/strutil"
)

// Two images, one service each, so one can change while the other stays in its group.
const (
	dbImg  = "example/db:1"
	webImg = "example/web:1"
)

// newGroupsTestProcessor returns a processor for db and web, both running before the
// run, their images on disk.
func newGroupsTestProcessor(command string) *consoleEventProcessor {
	p := NewConsoleEventProcessor(context.Background(), nil, command,
		map[string][]string{dbImg: {"db"}, webImg: {"web"}}, []string{dbImg, webImg},
		map[string]string{}, "proj", false, 0, true, nil, nil).(*consoleEventProcessor)
	p.preRun = map[string]string{"db": "running", "web": "running"}
	p.imageMetaBefore[dbImg] = imageMeta{}
	p.imageMetaBefore[webImg] = imageMeta{}
	return p
}

// renderPlain returns the processor's lines, plain, at level, with one space after a
// label (N noun:) whatever column alignNames moved its names to.
func renderPlain(p *consoleEventProcessor, level int) string {
	return unalignNames(strings.Join(plainLines(untableLines(p.buildLines(160, level))), "\n"))
}

// untableLines returns a table's rows (tableLines) as plain lines: a heading row's
// text, a row's status cell, the gutter's space and its detail cell, then a timer
// when it has one. Borders are dropped.
func untableLines(lines []string) []string {
	var out []string
	heading, top := false, true
	for _, l := range lines {
		r := []rune(semstyle.ToPlain(l))
		if len(r) == 0 {
			continue
		}
		if r[0] != '│' && r[0] != '|' {
			// A border: the top one says whether heading rows follow.
			heading = top && len(r) > 1+tableStatusW && (r[1+tableStatusW] == '─' || r[1+tableStatusW] == '-')
			top = false
			continue
		}
		body := string(r[:len(r)-1])
		cut := max(strings.LastIndexAny(body, "│|"), 0)
		rest := []rune(body[:cut])
		_, sepW := utf8.DecodeRuneInString(body[cut:])
		timer := strings.TrimSpace(body[cut+sepW:])
		var line string
		if heading {
			line = string(rest[1:])
		} else {
			line = string(rest[1:1+tableStatusW]) + " " + string(rest[2+tableStatusW:])
		}
		line = strings.TrimRight(line, " ")
		if timer != "" {
			line += "  " + timer
		}
		out = append(out, line)
	}
	return out
}

// renderGrouped returns groupedLines' lines as the display shows them, each heading's
// rule at its shortest.
func renderGrouped(p *consoleEventProcessor, lines []string, timers []timerEntry) []string {
	out := slices.Clone(lines)
	for i, e := range timers {
		if e.rule {
			out[i] += p.headingRule(0)
		}
	}
	return out
}

// alignedLabel matches a label (N noun:) and the spaces after it.
var alignedLabel = regexp.MustCompile(`(\d+ [^\s:]+:) +`)

// unalignNames returns s with one space after each label (N noun:).
func unalignNames(s string) string {
	return alignedLabel.ReplaceAllString(s, "$1 ")
}

func TestServicesStartInTheGroupOfTheirState(t *testing.T) {
	p := newGroupsTestProcessor("up")
	p.preRun = map[string]string{"db": "running", "web": "stopped"}
	got := renderPlain(p, 0)
	if !strings.Contains(got, "Not Running      1 service: web") || !strings.Contains(got, "Running          1 service: db") || strings.Contains(got, "db:") {
		t.Errorf("display =\n%s\nwant web in Not Running and db in Running, without rows", got)
	}
	if strings.Index(got, "Not Running") > strings.Index(got, "Running") {
		t.Errorf("display =\n%s\nwant Not Running before Running", got)
	}
	delete(p.preRun, "web") // no container yet
	if got := renderPlain(p, 0); !strings.Contains(got, "Not Created      1 service: web") {
		t.Errorf("display =\n%s\nwant web in Not Created", got)
	}
	delete(p.imageMetaBefore, webImg) // nor its image: pulling it comes first
	if got := renderPlain(p, 0); !strings.Contains(got, "Not Pulled       1 service: web") {
		t.Errorf("display =\n%s\nwant web in Not Pulled", got)
	}
}

func TestPullStartsByWhatsOnDisk(t *testing.T) {
	p := newGroupsTestProcessor("pull")
	delete(p.imageMetaBefore, webImg) // web's image isn't on disk
	got := renderPlain(p, 0)
	if !strings.Contains(got, "Not Pulled       1 service: web") || !strings.Contains(got, "Cached           1 service: db") {
		t.Errorf("display =\n%s\nwant web in Not Pulled and db in Cached", got)
	}
}

func TestUntouchedServicesSettleInTheRunningGroup(t *testing.T) {
	p := newGroupsTestProcessor("up")
	p.On(containerEvent("db", api.StatusRunning, api.Done))
	p.On(containerEvent("web", api.StatusRunning, api.Done))
	got := renderPlain(p, 0)
	if !strings.Contains(got, "Running        2 services: db, web") || strings.Contains(got, "image:") {
		t.Errorf("display =\n%s\nwant db and web in the Running group, their images with them", got)
	}
}

func TestAChangedServiceLeavesItsGroup(t *testing.T) {
	p := newGroupsTestProcessor("up")
	p.On(containerEvent("db", "Recreated", api.Done))
	got := renderPlain(p, 0)
	// db has its own row, first; web stays in Running, the group's count down to 1.
	if !strings.Contains(got, "Recreated      1 service: db") || !strings.Contains(got, "Running          1 service: web") {
		t.Errorf("display =\n%s\nwant db's own row and only web in Running", got)
	}
	if strings.Index(got, "db:") > strings.Index(got, "1 service: web") {
		t.Errorf("display =\n%s\nwant the changed row before the groups", got)
	}
}

func TestAnImageCheckAloneDoesntChangeAService(t *testing.T) {
	p := newGroupsTestProcessor("update")
	p.On(api.Resource{ID: dbImg, Status: api.Working, Text: api.StatusPulling}) // update checks every image
	if got := renderPlain(p, 0); !strings.Contains(got, "Processing       1 service: db") || strings.Contains(got, " changed ─") {
		t.Errorf("display =\n%s\nwant db Processing under unchanged, no row of its own, while its image is only checked", got)
	}
	p.On(api.Resource{ID: "layer1", ParentID: dbImg, Status: api.Working, Text: api.StatusDownloading})
	if got := renderPlain(p, 0); !strings.Contains(got, "db:") || !strings.Contains(got, "1 service: web") {
		t.Errorf("display =\n%s\nwant db's own row once a layer downloads", got)
	}
}

func TestUnhealthyServiceGetsItsOwnRow(t *testing.T) {
	p := newGroupsTestProcessor("up")
	p.On(containerEvent("db", api.StatusRunning, api.Done))
	p.On(containerEvent("web", api.StatusRunning, api.Done))
	p.setHealth("web", "web", healthUnhealthy)
	if got := renderPlain(p, 0); !strings.Contains(got, "web:") || !strings.Contains(got, "1 service: db") {
		t.Errorf("display =\n%s\nwant web's own row and db in the Running group", got)
	}
}

func TestVerboseNestsRowsUnderHeadings(t *testing.T) {
	p := newGroupsTestProcessor("up")
	p.On(containerEvent("db", "Recreated", api.Done))
	p.On(containerEvent("web", api.StatusRunning, api.Done))
	got := renderPlain(p, dockerlayout.VerboseDetails)
	changed, unchanged := strings.Index(got, "Recreated    ─ changed ─"), strings.Index(got, "Running      ─ unchanged ─")
	if changed < 0 || unchanged < changed {
		t.Fatalf("-v display =\n%s\nwant changed, then unchanged, each with its rows' word", got)
	}
	// A service's row, its image under it, stands in for its kind's heading, the status
	// column staying put.
	if db := strings.Index(got, "Recreated      1 service: db"); db < changed || db > unchanged {
		t.Errorf("-v display =\n%s\nwant db under changed", got)
	}
	if web := strings.Index(got, "Running        1 service: web"); web < unchanged {
		t.Errorf("-v display =\n%s\nwant web under unchanged", got)
	}
	if strings.Contains(got, "Complete       1 service:") {
		t.Errorf("-v display =\n%s\nwant no heading line over a row that says the same", got)
	}
}

func TestNetworksGroupLikeServices(t *testing.T) {
	p := newGroupsTestProcessor("up")
	p.networks = resourceDecl{names: []string{"proj_default", "proj_backend"}, exists: map[string]bool{"proj_default": true}}
	got := renderPlain(p, 0)
	// Before the run reaches them: one exists, one isn't created yet; both unchanged so far.
	if strings.Contains(got, " changed ─") || !strings.Contains(got, "Not Created      1 network: proj_backend") || !strings.Contains(got, "Existing         1 network: proj_default") {
		t.Errorf("display =\n%s\nwant proj_backend Not Created and proj_default Existing, both unchanged", got)
	}
	// compose creates proj_backend: it gets its own row under changed.
	p.On(api.Resource{ID: "Network proj_backend", Status: api.Done, Text: api.StatusCreated})
	p.On(containerEvent("db", api.StatusRunning, api.Done))
	p.On(containerEvent("web", api.StatusRunning, api.Done))
	p.finished, p.succeeded = true, true
	got = renderPlain(p, 0)
	changed, unchanged := strings.Index(got, "Created      ─ changed ─"), strings.Index(got, "Complete     ─ unchanged ─")
	if changed < 0 || unchanged < changed || !strings.Contains(got, "Created        1 network:") || !strings.Contains(got, "Created        1 network: proj_backend") || !strings.Contains(got, "Existing       1 network: proj_default") {
		t.Errorf("display =\n%s\nwant proj_backend Created under changed, proj_default still Existing under unchanged", got)
	}
}

func TestChangedHoldsEachKindThatChanged(t *testing.T) {
	p := newGroupsTestProcessor("up")
	p.networks = resourceDecl{names: []string{"proj_default"}, exists: map[string]bool{}}
	p.On(api.Resource{ID: "Network proj_default", Status: api.Done, Text: api.StatusCreated})
	p.On(containerEvent("db", api.StatusCreated, api.Done))
	p.On(containerEvent("web", api.StatusRunning, api.Done))
	p.finished, p.succeeded = true, true
	got := renderPlain(p, 0)
	changed, svcs, nets, unchanged := strings.Index(got, "changed ─"), strings.Index(got, "1 service: db"),
		strings.Index(got, "1 network:"), strings.Index(got, "unchanged ─")
	if strings.Count(got, " changed ─") != 1 || changed > svcs || svcs > nets || nets > unchanged ||
		!strings.Contains(got, "Running        1 service: web") || strings.Contains(got, "services:") {
		t.Errorf("display =\n%s\nwant one changed holding 1 service: then 1 network:, web under unchanged, no section headings", got)
	}
}

func TestCombineStates(t *testing.T) {
	for _, tc := range []struct {
		in   []sectionRollupState
		want sectionRollupState
	}{
		{[]sectionRollupState{rollupComplete, rollupComplete}, rollupComplete},
		{[]sectionRollupState{rollupPending, rollupPending}, rollupPending},
		{[]sectionRollupState{rollupPending, rollupComplete}, rollupProcessing},
		{[]sectionRollupState{rollupComplete, rollupWarning, rollupProcessing}, rollupWarning},
		{[]sectionRollupState{rollupWarning, rollupError}, rollupError},
	} {
		if got := combineStates(tc.in); got != tc.want {
			t.Errorf("combineStates(%v) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestHealthNoResultIsAWarning(t *testing.T) {
	p := newGroupsTestProcessor("up")
	p.On(containerEvent("db", api.StatusStarted, api.Done))
	p.setHealth("db", "db", healthStarting)
	if p.healthNoResult("db") {
		t.Fatal("no result while the run still waits for the first check")
	}
	p.healthWaitDone = true // the wait ran out with no result
	if icon := semstyle.ToPlain(p.serviceIcon(p.tasks["db"], api.Done)); icon != p.icons().warn {
		t.Errorf("db's icon = %q, want a warning", icon)
	}
	if state := p.rollupState([]string{"db"}, nil); state != rollupWarning {
		t.Errorf("rollup = %v, want a warning", state)
	}
}

func TestNestLineKeepsTheStatusColumn(t *testing.T) {
	pad := strings.Repeat(" ", sectionStatusW-len("Running"))
	line := globalIndent + "{{|DockerMarkerDone|}}✓{{[-]}} {{|App|}}Running{{[-]}}" + pad + sectionChildIndent + "{{|App|}}db{{[-]}}:"
	got := strings.Join(plainLines([]string{nestLine(line)}), "")
	if want := "✓ Running" + pad + sectionChildIndent + strings.Repeat(" ", nestW) + "db:"; got != want {
		t.Errorf("nestLine = %q, want %q", got, want)
	}
}

func TestPullGroupsCachedImages(t *testing.T) {
	p := newGroupsTestProcessor("pull")
	p.finished, p.succeeded = true, true // both checks found nothing to pull
	if got := renderPlain(p, 0); !strings.Contains(got, "Cached         2 services: db, web") {
		t.Errorf("display =\n%s\nwant db and web in the Cached group", got)
	}
}

func TestAFailureFoldsWhatItDidntReach(t *testing.T) {
	p := newGroupsTestProcessor("up")
	p.On(containerEvent("db", api.StatusRunning, api.Done))
	p.On(containerEvent("web", api.StatusRunning, api.Done))
	if !p.groupsRows() {
		t.Fatal("nothing failed, yet the rows aren't grouped")
	}
	// A failure still groups up's rows, except with -v (or in the log), which shows
	// every row in its place; a failed teardown shows every row.
	p.On(api.Resource{ID: "Container web", Status: api.Error, Text: "port is already allocated"})
	if !p.groupsRows() {
		t.Error("a row failed, and the rows aren't grouped")
	}
	p.buildLevel = dockerlayout.VerboseDetails
	if p.groupsRows() {
		t.Error("a row failed at -v, yet the rows are grouped")
	}
	s := newGroupsTestProcessor("stop")
	s.finished, s.succeeded = true, false
	if s.groupsRows() {
		t.Error("a failed teardown's rows are grouped")
	}
	q := newGroupsTestProcessor("up")
	q.finished, q.succeeded = true, false // failed with no row of its own, e.g. a pull that failed first
	// A pull still going when the run fails ends Interrupted, not stuck Pulling.
	r := newGroupsTestProcessor("up")
	r.On(api.Resource{ID: dbImg, Status: api.Working, Text: api.StatusPulling})
	r.succeeded = false
	r.finalizeActiveTasks()
	if img := r.tasks[dbImg]; img.text != interruptedText || img.status != api.Warning {
		t.Errorf("image = %q %v, want Interrupted", img.text, img.status)
	}
	// The rows a failed run never reached fold as Interrupted, under a heading that is
	// a warning: nothing there failed. With -v, every row in its place.
	got := renderPlain(q, 0)
	if !strings.Contains(got, "⚠ Interrupted    2 services: db, web") || !strings.Contains(got, "⚠ Interrupted  ─ unchanged ─") || strings.Contains(got, "Pending") {
		t.Errorf("display =\n%s\nwant the unreached rows folded Interrupted under a warning", got)
	}
	if got := renderPlain(q, dockerlayout.VerboseDetails); !strings.Contains(got, "Interrupted    db:") || !strings.Contains(got, "services:") {
		t.Errorf("-v display =\n%s\nwant every row in the services: section", got)
	}
}

func TestTeardownGroups(t *testing.T) {
	// down: db removed under changed; web, with no container, Not Created under unchanged.
	p := newGroupsTestProcessor("down")
	delete(p.preRun, "web")
	if got := renderPlain(p, 0); !strings.Contains(got, "Running          1 service: db") || !strings.Contains(got, "Not Created      1 service: web") || strings.Contains(got, " changed ─") {
		t.Errorf("down display before any event =\n%s\nwant db Running (to be removed) and web Not Created, nothing changed yet", got)
	}
	p.On(containerEvent("db", api.StatusRemoved, api.Done))
	p.finished, p.succeeded = true, true
	got := renderPlain(p, 0)
	changed, unchanged := strings.Index(got, "Removed      ─ changed ─"), strings.Index(got, "Not Created  ─ unchanged ─")
	if changed < 0 || unchanged < changed || !strings.Contains(got, "Removed        1 service: db") || !strings.Contains(got, "Not Created    1 service: web") || strings.Contains(got, "services:") {
		t.Errorf("down display =\n%s\nwant db Removed under changed, web Not Created under unchanged, no services: section", got)
	}

	// stop: web, already stopped, stays unchanged though compose reports stopping it.
	q := newGroupsTestProcessor("stop")
	q.preRun["web"] = "stopped"
	q.On(containerEvent("db", api.StatusStopped, api.Done))
	q.On(containerEvent("web", api.StatusStopped, api.Done))
	q.finished, q.succeeded = true, true
	if got := renderPlain(q, 0); !strings.Contains(got, "Stopped        1 service: db") || !strings.Contains(got, "Not Running    1 service: web") {
		t.Errorf("stop display =\n%s\nwant db Stopped under changed and web in the Not Running group", got)
	}

	// restart: web, not running before, is started rather than restarted.
	r := newGroupsTestProcessor("restart")
	r.preRun["web"] = "stopped"
	r.On(containerEvent("db", api.StatusRestarted, api.Done))
	r.On(containerEvent("web", api.StatusRestarted, api.Done))
	r.finished, r.succeeded = true, true
	if got := renderPlain(r, 0); !strings.Contains(got, "Restarted        db:") || !strings.Contains(got, "Started          web:") {
		t.Errorf("restart display =\n%s\nwant db Restarted and web Started", got)
	}

	// A failed teardown shows every row under the services: section.
	q.On(api.Resource{ID: "Container db", Status: api.Error, Text: "permission denied"})
	if got := renderPlain(q, 0); !strings.Contains(got, "services:") || strings.Contains(got, "changed ─") {
		t.Errorf("failed stop display =\n%s\nwant the services: section, ungrouped", got)
	}
}

func TestTeardownTargets(t *testing.T) {
	preRun := map[string]string{"a": "running", "b": preRunPaused, "c": "stopped", "d": healthHealthy}
	names := []string{"a", "b", "c", "d", "e"} // e has no container
	for _, tc := range []struct {
		command string
		want    []string
	}{
		{"pause", []string{"a", "d"}},
		{"unpause", []string{"b"}},
		{"kill", []string{"a", "b", "d"}},
	} {
		if got, ok := teardownTargets(tc.command, names, preRun); !ok || !slices.Equal(got, tc.want) {
			t.Errorf("teardownTargets(%s) = %v, %v; want %v", tc.command, got, ok, tc.want)
		}
	}
	if got, ok := teardownTargets("stop", names, preRun); ok || got != nil {
		t.Errorf("teardownTargets(stop) = %v, %v; want every service left to compose", got, ok)
	}
	if got, ok := teardownTargets("kill", []string{"c", "e"}, preRun); !ok || len(got) != 0 {
		t.Errorf("teardownTargets(kill) of stopped services = %v, %v; want none to act on", got, ok)
	}
}

func TestTeardownLeavesStatesAlone(t *testing.T) {
	// pause: web, already paused, is left in the Paused group; db is paused.
	p := newGroupsTestProcessor("pause")
	p.preRun["web"] = preRunPaused
	p.On(containerEvent("db", pausedText, api.Done))
	p.finished, p.succeeded = true, true
	if got := renderPlain(p, 0); !strings.Contains(got, "Paused         1 service: db") || !strings.Contains(got, "Paused         1 service: web") {
		t.Errorf("pause display =\n%s\nwant db Paused under changed and web in the Paused group", got)
	}

	// unpause with nothing paused: both left Running, nothing changed.
	q := newGroupsTestProcessor("unpause")
	q.finished, q.succeeded = true, true
	if got := renderPlain(q, 0); !strings.Contains(got, "Running        2 services: db, web") || strings.Contains(got, " changed ─") {
		t.Errorf("unpause display =\n%s\nwant both Running under unchanged", got)
	}

	// kill: web, stopped, is Not Running, not Killed.
	r := newGroupsTestProcessor("kill")
	r.preRun["web"] = "stopped"
	r.On(containerEvent("db", api.StatusKilled, api.Done))
	r.finished, r.succeeded = true, true
	if got := renderPlain(r, 0); !strings.Contains(got, "Killed         1 service: db") || !strings.Contains(got, "Not Running    1 service: web") {
		t.Errorf("kill display =\n%s\nwant db Killed and web Not Running", got)
	}

	// stop of a paused service stops it: a change, not Not Running.
	s := newGroupsTestProcessor("stop")
	s.preRun["web"] = preRunPaused
	s.On(containerEvent("db", api.StatusStopped, api.Done))
	s.On(containerEvent("web", api.StatusStopped, api.Done))
	s.finished, s.succeeded = true, true
	// Both stopped the same way, so they fold into one line.
	if got := renderPlain(s, 0); !strings.Contains(got, "Stopped        2 services: db, web") || strings.Contains(got, "Not Running") {
		t.Errorf("stop display =\n%s\nwant paused web Stopped with db under changed", got)
	}

	// restart of a paused service is a restart, not a start.
	u := newGroupsTestProcessor("restart")
	u.preRun["web"] = preRunPaused
	u.On(containerEvent("web", api.StatusRestarted, api.Done))
	u.finished, u.succeeded = true, true
	if got := renderPlain(u, 0); !strings.Contains(got, "Restarted        web:") {
		t.Errorf("restart display =\n%s\nwant paused web Restarted", got)
	}
}

func TestScheduledJobsGroup(t *testing.T) {
	p := newGroupsTestProcessor("up")
	p.jobs = jobDecls(&types.Project{Jobs: types.Jobs{
		"backup": scheduledJob("0 3 * * *", ""),
		"report": scheduledJob("0 4 * * *", ""),
	}})
	p.On(api.Resource{ID: "Job backup", Status: api.Done, Text: api.StatusRunning}) // registered by an earlier up
	p.On(api.Resource{ID: "Job report", Status: api.Done, Text: api.StatusCreated}) // registered now
	got := renderPlain(p, 0)
	if !strings.Contains(got, "Scheduled      1 job: report") || !strings.Contains(got, "Scheduled      1 job: backup") {
		t.Errorf("jobs =\n%s\nwant report's own row and backup in the Scheduled group", got)
	}
}

func TestSummaryLine(t *testing.T) {
	p := newHealthTestProcessor() // 2 services sharing 1 image
	p.projectNetworks = 1
	p.jobs = jobDecls(&types.Project{Jobs: types.Jobs{"backup": scheduledJob("* * * * *", "")}})
	got := strings.Join(plainLines([]string{p.buildSummaryLine()}), "")
	if want := "up: 2 services (1 image), 1 network, 1 job"; !strings.HasSuffix(got, want) {
		t.Errorf("summary = %q, want it to end %q", got, want)
	}
	p.command = "down" // a teardown counts the networks it removed, none here
	if got := strings.Join(plainLines([]string{p.buildSummaryLine()}), ""); strings.Contains(got, "network") {
		t.Errorf("down summary = %q, want no network it didn't remove", got)
	}
}

func TestGroupLinesWrapAllNames(t *testing.T) {
	p := newHealthTestProcessor()
	var names []string
	for i := range 30 {
		names = append(names, fmt.Sprintf("service%02d", i))
	}
	lines := p.groupLines("Running", false, names, "service", "services", 100)
	if len(lines) < 2 {
		t.Fatalf("lines = %q, want the names wrapped", plainLines(lines))
	}
	// Columns in runes: the first line's ✓ is one column but three bytes.
	column := func(s, sub string) int { return len([]rune(s[:strings.Index(s, sub)])) }
	first := semstyle.ToPlain(lines[0])
	start := column(first, "service00")
	all := ""
	for i, l := range lines {
		plain := semstyle.ToPlain(l)
		if w := len([]rune(plain)); w > 100 {
			t.Errorf("line %q is %d wide, more than 100", plain, w)
		}
		if i > 0 && column(plain, "service") != start {
			t.Errorf("line %q doesn't line up under the first name", plain)
		}
		all += plain
	}
	if !strings.Contains(first, "30 services:") || !strings.Contains(all, "service29") || strings.Contains(all, "…") {
		t.Errorf("lines = %q, want the count and every name", plainLines(lines))
	}
}

func TestIdenticalRowsFold(t *testing.T) {
	const img = "example/radarr:1"
	p := NewConsoleEventProcessor(context.Background(), nil, "up",
		map[string][]string{img: {"radarr", "radarr__4k"}}, []string{img},
		map[string]string{}, "proj", false, 0, true, nil, nil).(*consoleEventProcessor)
	p.preRun = map[string]string{"radarr": "running", "radarr__4k": "running"}
	p.imageMetaBefore[img] = imageMeta{}
	// Both being recreated show the same thing: one line, still working.
	p.On(containerEvent("radarr", "Recreate", api.Working))
	p.On(containerEvent("radarr__4k", "Recreate", api.Working))
	if got := renderPlain(p, 0); !strings.Contains(got, "2 services: radarr, radarr__4k") {
		t.Errorf("display while working =\n%s\nwant both folded while recreating", got)
	}
	// One done, one still working: different statuses, separate rows.
	p.On(containerEvent("radarr", "Recreated", api.Done))
	if got := renderPlain(p, 0); !strings.Contains(got, "radarr:") || !strings.Contains(got, "radarr__4k:") {
		t.Errorf("display with one done =\n%s\nwant each on its own row", got)
	}
	// Both done the same way: one line naming them, the image once.
	p.On(containerEvent("radarr", "Recreated", api.Done))
	p.On(containerEvent("radarr__4k", "Recreated", api.Done))
	p.finished, p.succeeded = true, true
	got := renderPlain(p, 0)
	if !strings.Contains(got, "Recreated      2 services: radarr, radarr__4k") || strings.Count(got, "image: example/radarr:1") != 1 {
		t.Errorf("display =\n%s\nwant both folded into one Recreated line, the image once", got)
	}
	// -v folds them too: the instances show the same thing, the image once.
	if got := renderPlain(p, dockerlayout.VerboseDetails); !strings.Contains(got, "2 services: radarr, radarr__4k") || strings.Count(got, "image: example/radarr:1") != 1 {
		t.Errorf("-v display =\n%s\nwant the instances folded, the image once", got)
	}
}

func TestTeardownFoldsIdenticalRows(t *testing.T) {
	p := newGroupsTestProcessor("down")
	// db still stopping, web removed: different statuses, separate rows.
	p.On(containerEvent("db", api.StatusStopping, api.Working))
	p.On(containerEvent("web", api.StatusRemoved, api.Done))
	if got := renderPlain(p, 0); !strings.Contains(got, "db:") || !strings.Contains(got, "web:") {
		t.Errorf("display while db stops =\n%s\nwant each on its own row", got)
	}
	p.On(containerEvent("db", api.StatusRemoved, api.Done))
	p.finished, p.succeeded = true, true
	if got := renderPlain(p, 0); !strings.Contains(got, "Removed        2 services: db, web") {
		t.Errorf("display =\n%s\nwant both folded into one Removed line", got)
	}
	if got := renderPlain(p, dockerlayout.VerboseDetails); !strings.Contains(got, "2 services: db, web") {
		t.Errorf("-v display =\n%s\nwant both folded at -v too", got)
	}
}

func TestImageCheckShowsAsProcessing(t *testing.T) {
	p := newGroupsTestProcessor("update")
	// db's image is being checked: it leaves Running for Processing.
	p.On(api.Resource{ID: dbImg, Status: api.Working, Text: api.StatusPulling})
	if got := renderPlain(p, 0); !strings.Contains(got, "Processing       1 service: db") || !strings.Contains(got, "Running          1 service: web") {
		t.Errorf("display while db's image is checked =\n%s\nwant db Processing and web Running", got)
	}
	// Its check done, it leaves Processing (where it goes depends on what the check
	// found; a real run's layers come from the inspect before the pull).
	p.On(api.Resource{ID: dbImg, Status: api.Done, Text: api.StatusPulled})
	p.On(containerEvent("db", api.StatusRunning, api.Done))
	p.On(containerEvent("web", api.StatusRunning, api.Done))
	p.finished, p.succeeded = true, true
	if got := renderPlain(p, 0); strings.Contains(got, "Processing") {
		t.Errorf("display after the check =\n%s\nwant no Processing group", got)
	}
}

func TestSharedImageSplitsBetweenChangedAndUnchanged(t *testing.T) {
	const img = "example/sonarr:1"
	svcs := []string{"sonarr", "sonarr__4k", "sonarr__alt", "sonarr__alt4k"}
	p := NewConsoleEventProcessor(context.Background(), nil, "update",
		map[string][]string{img: svcs}, []string{img},
		map[string]string{}, "proj", false, 0, true, nil, nil).(*consoleEventProcessor)
	p.preRun = map[string]string{"sonarr": "stopped", "sonarr__4k": "stopped", "sonarr__alt": "running", "sonarr__alt4k": "running"}
	// The image is unchanged, but the two brought up show the version they now run
	// under it: that is their change, not their siblings'.
	p.imageMetaBefore[img] = imageMeta{version: "5.0.0", digest: "sha256:aaa"}
	p.imageMetaAfter[img] = imageMeta{version: "5.0.0", digest: "sha256:aaa"}
	// The two stopped are started; the two running are left as they were.
	p.On(containerEvent("sonarr", api.StatusStarted, api.Done))
	p.On(containerEvent("sonarr__4k", api.StatusStarted, api.Done))
	p.On(containerEvent("sonarr__alt", api.StatusRunning, api.Done))
	p.On(containerEvent("sonarr__alt4k", api.StatusRunning, api.Done))
	p.finished, p.succeeded = true, true
	got := renderPlain(p, 0)
	changed, unchanged := strings.Index(got, " changed ─"), strings.Index(got, "unchanged ─")
	started := strings.Index(got, "Started        2 services: sonarr, sonarr__4k")
	running := strings.Index(got, "Running        2 services: sonarr__alt, sonarr__alt4k")
	if changed < 0 || started < changed || started > unchanged || running < unchanged {
		t.Errorf("display =\n%s\nwant the two started under changed, the two left running under unchanged", got)
	}
}

func TestComposeHeading(t *testing.T) {
	for command, want := range map[string]string{
		"up": "docker compose up", "update": "docker compose up --pull always",
		"restart": "docker compose restart", "run": "docker compose run",
	} {
		if got := composeHeading(command); got != want {
			t.Errorf("composeHeading(%q) = %q, want %q", command, got, want)
		}
	}
	p := newGroupsTestProcessor("update")
	if got := renderPlain(p, 0); !strings.Contains(got, "docker compose up --pull always: 2 services") {
		t.Errorf("display =\n%s\nwant the docker command in the heading", got)
	}
}

func TestLoneRowStandsInForItsHeading(t *testing.T) {
	colon := "{{|DockerColon|}}:{{[-]}}"
	row := rowLine("Restarted", "{{|N|}}db{{[-]}}") + colon
	got, ok := labelRow(row, 1, "service", "services")
	if want := visibleText(rowLine("Restarted", "1 service: db")); !ok || visibleText(got) != want {
		t.Errorf("labelRow = %q, %v; want %q: the row labelled, with no colon after db", visibleText(got), ok, want)
	}
	if !strings.Contains(got, "{{|DockerTitle|}}{{[::U]}}1 service{{[-]}}") {
		t.Errorf("labelRow = %q, want the label as a folded title, underlined", got)
	}
	// A title is its items' colour at high intensity, bold; underlined too when names are
	// folded onto it.
	if got := groupHeading("I", "T", "Running", 2, "service", "services"); !strings.Contains(got, "{{|DockerTitle|}}2 services{{[-]}}") || strings.Contains(got, "[::U]") {
		t.Errorf("groupHeading = %q, want the title style, not underlined", got)
	}
	for noun, want := range map[string]string{"services": "{{|DockerTitle|}}{{[::U]}}2 services{{[-]}}{{|DockerColon|}}:{{[-]}}", "images": "{{|DockerTitleImage|}}{{[::U]}}2 images{{[-]}}{{|DockerColon|}}:{{[-]}}", "networks": "{{|DockerTitle|}}{{[::U]}}2 networks{{[-]}}{{|DockerColon|}}:{{[-]}}", "volumes": "{{|DockerTitle|}}{{[::U]}}2 volumes{{[-]}}{{|DockerColon|}}:{{[-]}}"} {
		if got := dockerlayout.Label(2, noun, true); got != want {
			t.Errorf("Label(2, %q, true) = %q, want %q", noun, got, want)
		}
	}
	if got, want := dockerlayout.Label(1, "network", false), "{{|DockerTitle|}}1 network{{[-]}}{{|DockerColon|}}:{{[-]}}"; got != want {
		t.Errorf("Label(1, network, false) = %q, want %q", got, want)
	}
	// The name keeps its style: the label goes before its tag, not after.
	if want := "{{[-]}} {{|N|}}db{{[-]}}"; !strings.Contains(got, want) {
		t.Errorf("labelRow = %q, want the name's style tag after the label: %q", got, want)
	}
	if _, ok := labelRow(row+" more", 1, "service", "services"); ok {
		t.Error("labelRow took a line that doesn't end with the name and colon")
	}
	if l := sharedStatus([]string{rowLine("Running", "a"), rowLine("Running", "b")}); l.word != "Running" {
		t.Errorf("sharedStatus word = %q, want Running", l.word)
	}
	if l := sharedStatus([]string{rowLine("Running", "a"), rowLine("Existing", "b")}); l.word != "" {
		t.Errorf("sharedStatus word = %q, want none for differing words", l.word)
	}
}

// rowLine returns a row's line with status word word and name name.
func rowLine(word, name string) string {
	return globalIndent + "X" + " " + word + strutil.Repeat(" ", sectionStatusW-len(word)) + sectionChildIndent + name + "{{|DockerColon|}}:{{[-]}}"
}

func TestGroupLineStatusAndTimerFollowTheTitle(t *testing.T) {
	p := newGroupsTestProcessor("restart")
	row := globalIndent + "{{|DockerMarkerDone|}}" + p.icons().done + "{{[-]}} " + serviceFinalTag + "Restarted{{[-]}}" + strutil.Repeat(" ", sectionStatusW-len("Restarted")) +
		sectionChildIndent + "{{|App|}}db{{[-]}}" + "{{|DockerColon|}}:{{[-]}}"
	k := kindGroups{singular: "service", plural: "services", changed: groupSet{
		count: 1, state: rollupComplete, lines: []string{row}, timers: []timerEntry{{style: timerService}},
	}}
	lines, timers := p.groupedLines([]kindGroups{k}, 120)
	if len(lines) != 2 || len(timers) != 2 {
		t.Fatalf("lines = %q, want the changed line and the lone row standing in for its heading", lines)
	}
	if !strings.Contains(lines[0], "{{|DockerGroupStatus|}}Restarted") || timers[0].style != timerGroup {
		t.Errorf("changed line = %q, timer style %v; want its status and timer in the group style", lines[0], timers[0].style)
	}
	if !strings.Contains(lines[1], serviceFinalTag+"Restarted") || timers[1].style != timerSection {
		t.Errorf("merged line = %q, timer style %v; want its status in the row style and its timer in the title style", lines[1], timers[1].style)
	}
}

func TestWarningWordPassesUpOnlyWhenTheRowsOwnIsOne(t *testing.T) {
	p := newGroupsTestProcessor("up")
	warn := p.groupLines(interruptedText, false, []string{"db", "web"}, "service", "services", 120)
	set := groupSet{count: 2, state: rollupWarning, lines: warn, timers: make([]timerEntry, len(warn))}
	if w := setLook(set, rollupWarning).word; w != interruptedText {
		t.Errorf("setLook of rows all Interrupted = %q, want Interrupted", w)
	}
	// Rows that say Running, whatever warning their set has, don't pass Running up as a warning.
	ok := p.groupLines(api.StatusRunning, false, []string{"db", "web"}, "service", "services", 120)
	if w := setLook(groupSet{count: 2, lines: ok}, rollupWarning).word; w != "" {
		t.Errorf("setLook of Running rows under a warning = %q, want none", w)
	}
	// Mixed words stay Warning.
	mixed := append(slices.Clone(warn), ok...)
	if w := setLook(groupSet{count: 4, lines: mixed}, rollupWarning).word; w != "" {
		t.Errorf("setLook of mixed rows = %q, want none", w)
	}
}

func TestRowsWithDifferentStatusWordsDontFold(t *testing.T) {
	// Two instances of one app share an image block, so their rows are compared for
	// folding; one is Recreated, the other Created.
	const img = "example/radarr:1"
	p := NewConsoleEventProcessor(context.Background(), nil, "up",
		map[string][]string{img: {"radarr", "radarr__4k"}}, []string{img},
		map[string]string{}, "proj", false, 0, true, nil, nil).(*consoleEventProcessor)
	p.preRun = map[string]string{"radarr": "running", "radarr__4k": "running"}
	p.imageMetaBefore[img] = imageMeta{}
	p.On(containerEvent("radarr", "Recreated", api.Done))
	p.On(containerEvent("radarr__4k", api.StatusCreated, api.Done))
	p.finished, p.succeeded = true, true
	recreated, created := regexp.MustCompile(`\bRecreated\b.*\bradarr\b`), regexp.MustCompile(`\bCreated\b.*\bradarr__4k\b`)
	for _, level := range []int{0, dockerlayout.VerboseDetails} {
		got := renderPlain(p, level)
		if !recreated.MatchString(got) || !created.MatchString(got) || strings.Contains(got, "2 services: radarr, radarr__4k") {
			t.Errorf("level %d display =\n%s\nwant radarr Recreated and radarr__4k Created on their own rows, not folded under one word", level, got)
		}
	}
}

func TestSummaryCountsOfTopLevelKindsShareAStyle(t *testing.T) {
	// Services, networks, volumes, models, jobs, containers and orphans sit at one level
	// of the compose file, so their counts share one colour; images are magenta.
	for _, noun := range []string{"services", "networks", "volumes", "models", "jobs", "containers", "orphans"} {
		if got, want := countLabel(2, strings.TrimSuffix(noun, "s"), noun), "{{|App|}}2 "+noun+"{{[-]}}"; got != want {
			t.Errorf("countLabel(%q) = %q, want %q", noun, got, want)
		}
	}
	if got, want := countLabel(2, "image", "images"), "{{|DockerImage|}}2 images{{[-]}}"; got != want {
		t.Errorf("countLabel(images) = %q, want %q", got, want)
	}
}

// detailLine returns a line under a row: a status word in its column, then a label and a value.
func detailLine(icon, tag, word, label string) string {
	return globalIndent + icon + " " + tag + word + "{{[-]}}" + strutil.Repeat(" ", sectionStatusW-len(word)) +
		sectionChildIndent + sectionChildIndent + label + "{{|DockerColon|}}:{{[-]}} value"
}

func TestHeadingIgnoresLinesUnderItsRows(t *testing.T) {
	p := newGroupsTestProcessor("up")
	row := globalIndent + "{{|DockerMarkerDone|}}" + p.icons().done + "{{[-]}} " + serviceFinalTag + "Recreated{{[-]}}" +
		strutil.Repeat(" ", sectionStatusW-len("Recreated")) + sectionChildIndent + "{{|App|}}jackett{{[-]}}{{|DockerColon|}}:{{[-]}}"
	lines := []string{
		row,
		detailLine("{{|DockerMarkerDone|}}"+p.icons().done+"{{[-]}}", "{{|DockerImage|}}", "Pulled", "image"),
		detailLine("{{|DockerInfo|}}i{{[-]}}", "{{|DockerInfo|}}", "Info", "version"),
		detailLine("{{|DockerInfo|}}i{{[-]}}", "{{|DockerInfo|}}", "Info", "built"),
	}
	if l := sharedStatus(lines); l.word != "Recreated" {
		t.Errorf("sharedStatus word = %q, want Recreated whatever sits under the row", l.word)
	}
	k := kindGroups{singular: "service", plural: "services", changed: groupSet{
		count: 1, state: rollupComplete, lines: lines, timers: make([]timerEntry, len(lines)),
	}}
	got, _ := p.groupedLines([]kindGroups{k}, 120)
	if !strings.Contains(got[0], "Recreated") || strings.Contains(got[0], "Complete") {
		t.Errorf("changed line = %q, want Recreated", got[0])
	}
	// A failure under the row shows through the state, not as Recreated.
	k.changed.state = rollupError
	got, _ = p.groupedLines([]kindGroups{k}, 120)
	if !strings.Contains(got[0], "Error") || strings.Contains(got[0], "Recreated") {
		t.Errorf("changed line with a failed image = %q, want Error", got[0])
	}
}

func TestHeadingTakesTheRowsInfoIcon(t *testing.T) {
	p := newGroupsTestProcessor("up")
	manual := func(name string) string {
		return globalIndent + "{{|DockerInfo|}}i{{[-]}} {{|DockerInfo|}}Manual{{[-]}}" + strutil.Repeat(" ", sectionStatusW-len("Manual")) +
			sectionChildIndent + name + "{{|DockerColon|}}:{{[-]}}"
	}
	done := globalIndent + "{{|DockerMarkerDone|}}" + p.icons().done + "{{[-]}} " + serviceFinalTag + "Created{{[-]}}" +
		strutil.Repeat(" ", sectionStatusW-len("Created")) + sectionChildIndent + "job" + "{{|DockerColon|}}:{{[-]}}"
	set := func(lines ...string) groupSet {
		return groupSet{count: len(lines), state: rollupComplete, lines: lines, timers: make([]timerEntry, len(lines))}
	}
	icon, tag, text := p.stateLineWord(rollupComplete, setLook(set(manual("a"), manual("b")), rollupComplete))
	if text != "Manual" || !strings.Contains(icon, "DockerInfo") || !strings.Contains(tag, "DockerInfo") {
		t.Errorf("heading over manual jobs = %q %q %q, want the info icon, style and Manual", icon, tag, text)
	}
	icon, _, text = p.stateLineWord(rollupComplete, setLook(set(manual("a"), done), rollupComplete))
	if text != "Complete" || strings.Contains(icon, "DockerInfo") {
		t.Errorf("heading over mixed rows = %q %q, want the generic Complete look", icon, text)
	}
}

// The changed and unchanged headings each get a rule, with no colon and no blank line
// between the two blocks.
func TestGroupHeadingsHaveRules(t *testing.T) {
	p := newGroupsTestProcessor("up")
	row := func(word, name string) string {
		return globalIndent + "{{|DockerMarkerDone|}}" + p.icons().done + "{{[-]}} " + serviceFinalTag + word + "{{[-]}}" +
			strutil.Repeat(" ", sectionStatusW-len(word)) + sectionChildIndent + name + "{{|DockerColon|}}:{{[-]}}"
	}
	set := func(word string) groupSet {
		return groupSet{count: 1, state: rollupComplete, lines: []string{row(word, "web")}, timers: make([]timerEntry, 1)}
	}
	both := kindGroups{singular: "service", plural: "services", changed: set("Recreated"), unchanged: set("Existing")}
	lines, timers := p.groupedLines([]kindGroups{both}, 120)
	if len(timers) != len(lines) {
		t.Fatalf("%d timers for %d lines", len(timers), len(lines))
	}
	var headings []string
	for i, e := range timers {
		if e.rule {
			headings = append(headings, strings.Fields(semstyle.ToPlain(lines[i]))[3])
		}
	}
	if strings.Join(headings, ",") != "changed,unchanged" || slices.Contains(lines, "") {
		t.Errorf("lines = %q, headings with rules = %q, want changed then unchanged and no blank line", lines, headings)
	}
}

// A heading's rule follows its title and runs to the line column's right edge, where
// the timer column starts, in the line characters setting's character.
func TestHeadingRuleReachesTheDetailCellsRightEdge(t *testing.T) {
	for _, ascii := range []bool{false, true} {
		p := newGroupsTestProcessor("up")
		p.asciiMode = ascii
		task := &consoleTask{status: api.Done, startTime: time.Now().Add(-1500 * time.Millisecond), endTime: time.Now()}
		status := globalIndent + "+ " + strutil.Repeat(" ", sectionStatusW)
		lines := []string{status + "unchanged", status + sectionChildIndent + strutil.Repeat("x", 60)}
		timers := []timerEntry{{task: task, style: timerGroup, rule: true}, {task: task, style: timerService}}
		var head, row string
		for _, l := range p.prependSummary(lines, timers) {
			switch plain := semstyle.ToPlain(l); {
			case strings.Contains(plain, "unchanged"):
				head = plain
			case strings.Contains(plain, "xxx"):
				row = plain
			}
		}
		want, other := "─", "-"
		if ascii {
			want, other = other, want
		}
		if hw, rw := utf8.RuneCountInString(head), utf8.RuneCountInString(row); hw != rw {
			t.Errorf("ascii=%v: heading %q is %d wide, want %d like %q", ascii, head, hw, rw, row)
		}
		// The rule fills the detail cell, ending at its border with no gap.
		v := map[bool]string{false: "│", true: "|"}[ascii]
		_, rest, titled := strings.Cut(head, "unchanged ")
		rule, _, bordered := strings.Cut(rest, v)
		if !titled || !bordered || utf8.RuneCountInString(rule) < minRuleW || strings.Trim(rule, want) != "" || strings.Contains(head, other) {
			t.Errorf("ascii=%v: heading = %q, want unchanged, then only %q out to the detail cell's border", ascii, head, want)
		}
	}
}
