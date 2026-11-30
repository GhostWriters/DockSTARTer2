package compose

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/GhostWriters/semstyle"
	"github.com/docker/compose/v5/pkg/api"
	"github.com/moby/moby/api/types/image"

	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/strutil"
)

// imageMeta is what the info lines under an image show about it.
type imageMeta struct {
	id      string // its local image ID, to tell which image a container ran
	version string // the app version its labels give
	built   string // when its publisher built it, in yyyy-mm-dd hh:mm:ss local time
	digest  string // its repo digest (sha256:…)
	source  string // its source repository URL
	// Its platform, to pick its manifest from a registry's multi-platform image.
	os, arch, variant string
}

// buildVersionRE finds the version in a LinuxServer build_version label, e.g.
// "Linuxserver.io version:- v1.6.2-ls372 Build-date:- 2026-11-11T01:16:29+00:00".
var buildVersionRE = regexp.MustCompile(`version:-\s*(\S+)`)

// metaFromInspect returns an image's details from its inspect, each left empty when
// the image doesn't say.
func metaFromInspect(r image.InspectResponse) imageMeta {
	var labels map[string]string
	if r.Config != nil {
		labels = r.Config.Labels
	}
	m := metaFromLabels(labels, r.Created)
	m.id = r.ID
	m.os, m.arch, m.variant = r.Os, r.Architecture, r.Variant
	if len(r.RepoDigests) > 0 {
		if _, digest, ok := strings.Cut(r.RepoDigests[0], "@"); ok {
			m.digest = digest
		}
	}
	return m
}

// metaFromLabels returns the version, build date and source an image's labels and
// creation time give, each left empty when they don't say: from a local image's
// inspect, or from its config on a registry.
func metaFromLabels(labels map[string]string, created string) imageMeta {
	var m imageMeta
	switch {
	case labels["org.opencontainers.image.version"] != "":
		m.version = labels["org.opencontainers.image.version"]
	case buildVersionRE.MatchString(labels["build_version"]):
		m.version = buildVersionRE.FindStringSubmatch(labels["build_version"])[1]
	case labels["org.label-schema.version"] != "":
		m.version = labels["org.label-schema.version"]
	default:
		m.version = labels["version"]
	}
	m.built = localTime(created)
	m.source = labels["org.opencontainers.image.source"]
	return m
}

// localTime returns an RFC 3339 timestamp in local time as the info lines show dates,
// yyyy-mm-dd hh:mm:ss, or "" when it doesn't parse.
func localTime(ts string) string {
	t, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil {
		return ""
	}
	return t.Local().Format("2006-01-02 15:04:05")
}

// inspectPreviousImages records, for each container running a different image than
// the one now on disk for its service (one pulled since it started, by an earlier
// pull or another tool), that image's details (prevMeta), or that it's gone
// (prevGone), so a run that recreates it onto the newer one can show old → new.
// Called from preflight, after imageMetaBefore is known.
func (p *consoleEventProcessor) inspectPreviousImages(ctx context.Context) {
	p.prevMeta = map[string]imageMeta{}
	p.prevGone = map[string]bool{}
	for svc, oldID := range p.preRunImage {
		img := p.imageForService(svc)
		onDisk, ok := p.imageMetaBefore[img]
		if img == "" || !ok || oldID == "" || oldID == onDisk.id {
			continue
		}
		info, err := p.dockerClient.ImageInspect(ctx, oldID)
		if err != nil {
			p.prevGone[svc] = true
			continue
		}
		meta := metaFromInspect(info.InspectResponse)
		p.prevMeta[svc] = meta
		p.checkVersionLink(img, meta)
	}
}

// staleImage returns, under status, the ID of the image svc's container runs when it
// isn't the one its tag now points to on disk (pulled since, not recreated); "" otherwise.
func (p *consoleEventProcessor) staleImage(svc string) string {
	if p.command != statusCommand {
		return ""
	}
	if _, ok := p.prevMeta[svc]; ok || p.prevGone[svc] {
		return p.preRunImage[svc]
	}
	return ""
}

// splitByImage splits svcs, one image's services (sorted), by the image their
// containers run, under status: a group for those on the image on disk and one for
// each older image, in the order of their first service. Any other command keeps them
// together.
func (p *consoleEventProcessor) splitByImage(svcs []string) [][]string {
	if p.command != statusCommand {
		return [][]string{svcs}
	}
	var current []string
	var older [][]string
	index := map[string]int{}
	for _, svc := range svcs {
		id := p.staleImage(svc)
		if id == "" {
			current = append(current, svc)
			continue
		}
		i, ok := index[id]
		if !ok {
			i = len(older)
			index[id] = i
			older = append(older, nil)
		}
		older[i] = append(older[i], svc)
	}
	out := older
	if len(current) > 0 {
		out = append(out, current)
	}
	slices.SortFunc(out, func(a, b []string) int { return strings.Compare(a[0], b[0]) })
	return out
}

// staleImageInfoLines returns the info lines under an image for its services whose
// containers run an older image than the one on disk (staleImage; svc is one of them):
// the version they run, or that their image is removed (with verbose its version,
// built, digest and source lines), and the image on disk as an update "on disk"; then
// an update on the registry, "not pulled", as imageInfoLines shows it.
func (p *consoleEventProcessor) staleImageInfoLines(imgName, svc string, termW int, verbose bool) []string {
	prev, current := p.tagVersions(p.prevMeta[svc], p.imageMetaBefore[imgName])
	// named is an image's name, its version or else its digest cut short (as an update
	// is named), and, in brackets, its build date and note.
	named := func(m imageMeta, note string) []infoPart {
		name := infoPart{m.version, p.versionURL(imgName, m)}
		if m.version == "" {
			name = infoPart{shortDigest(m.digest), ""}
		}
		inner := strings.TrimPrefix(m.built+", "+note, ", ")
		if name.text == "" {
			return []infoPart{{inner, ""}}
		}
		return []infoPart{name, {" (" + inner + ")", ""}}
	}
	type field struct {
		label string
		value []infoPart
	}
	// What the container runs: its version and build date, just the build date for an
	// image with no version, or that the image is removed; with verbose, as the other
	// blocks show theirs, version, built, digest (its ID cut short when, its tag moved
	// on, the image has none) and source each on a line.
	fields := []field{{"version", []infoPart{{prev.version, p.versionURL(imgName, prev)}, {" (" + prev.built + ")", ""}}}}
	switch {
	case p.prevGone[svc]:
		fields = []field{{"version", []infoPart{{"image removed", ""}}}}
	case verbose:
		id := field{"digest", []infoPart{{prev.digest, ""}}}
		if prev.digest == "" {
			id = field{"id", []infoPart{{shortDigest(prev.id), ""}}}
		}
		fields = []field{{"version", []infoPart{{prev.version, p.versionURL(imgName, prev)}}}, {"built", []infoPart{{prev.built, ""}}},
			id, {"source", []infoPart{{prev.source, prev.source}}}}
	case prev.version == "":
		fields = []field{{"built", []infoPart{{prev.built, ""}}}}
	case prev.built == "":
		fields = []field{{"version", []infoPart{{prev.version, p.versionURL(imgName, prev)}}}}
	}
	fields = append(fields, field{"update", named(current, "on disk")})
	if update := p.statusUpdateValue(imgName); update != nil {
		fields = append(fields, field{"update", update})
	}
	labelW := 0
	for _, f := range fields {
		if f.value[0].text != "" {
			labelW = max(labelW, len(f.label))
		}
	}
	var lines []string
	for _, f := range fields {
		if f.value[0].text != "" {
			lines = append(lines, p.infoLine(f.label, labelW, f.value, termW))
		}
	}
	return lines
}

// broughtUp reports whether this run brought svc's container up: created, started
// or recreated.
func (p *consoleEventProcessor) broughtUp(svc string) bool {
	t := p.tasks[svc]
	if t == nil || t.status != api.Done {
		return false
	}
	switch t.text {
	case api.StatusCreated, api.StatusStarted, "Recreated":
		return true
	}
	return false
}

// containerChange returns, for an image with a service this run brought up, the
// details of the image that service's container ran before when it was a different
// one (prev, hadPrev), or that that image is gone (gone). brought reports whether any
// service of the image was brought up at all.
func (p *consoleEventProcessor) containerChange(imgName string) (prev imageMeta, hadPrev, gone, brought bool) {
	for _, svc := range p.serviceIDsForImage(imgName) {
		if !p.broughtUp(svc) {
			continue
		}
		brought = true
		if m, ok := p.prevMeta[svc]; ok && !hadPrev {
			prev, hadPrev = m, true
		}
		gone = gone || p.prevGone[svc]
	}
	return prev, hadPrev, gone && !hadPrev, brought
}

// releaseURL returns the release page for a LinuxServer image's version, or "" for any
// other image. LinuxServer's GitHub repos tag every release with the exact version their
// labels give, so the link needs no check; other images' labels don't reliably match a
// release (2.1 vs v2.1, or a branch name), so findVersionLink checks theirs.
func releaseURL(m imageMeta) string {
	if m.version == "" || !strings.HasPrefix(m.source, "https://github.com/linuxserver/") {
		return ""
	}
	return strings.TrimSuffix(m.source, "/") + "/releases/tag/" + m.version
}

// infoPart is one piece of an info line's value, linked to url when it isn't "".
type infoPart struct{ text, url string }

// imageInfoLines returns the info lines under an image's row: with verbose its version,
// build date, digest and source; without it, only once a pull changed the image (its
// digest or version), its build date and, when that changed too, its version, each as
// "old → new", or once a first pull brought it, its version and build date as "→ new".
// A container this run brought up shows the version it now runs, as "old → new" (and
// its build date) when it ran a different image before, e.g. one pulled by an earlier
// pull, with verbose too. Under status, an image with a newer image for its tag on its
// registry shows the version it runs and an update line (statusUpdateValue). A version
// links to its release or tag page when versionURL has one; a version a Docker Hub tag
// gave its digest (tagVersions) replaces its labels'.
func (p *consoleEventProcessor) imageInfoLines(imgName string, termW int, verbose bool) []string {
	before, hadBefore := p.imageMetaBefore[imgName]
	after, pulled := p.imageMetaAfter[imgName]
	labelled := before // the current image's details as its labels give them
	if pulled {
		labelled = after
	}
	before, after = p.tagVersions(before, after)
	current := before
	if pulled {
		current = after
	}
	differs := func(old, cur string) bool { return hadBefore && pulled && old != "" && cur != "" && old != cur }
	versionChanged := differs(before.version, after.version)
	imageChanged := versionChanged || differs(before.digest, after.digest)

	version := []infoPart{{current.version, p.versionURL(imgName, current)}}
	if versionChanged {
		version = []infoPart{{before.version, p.versionURL(imgName, before)}, {" → ", ""}, {after.version, p.versionURL(imgName, after)}}
	}
	built := []infoPart{{current.built, ""}}
	if imageChanged && differs(before.built, after.built) {
		built = []infoPart{{before.built, ""}, {" → ", ""}, {after.built, ""}}
	}

	// A container brought up onto a different image than it ran before: old → new,
	// when this run's own pull doesn't already show a change.
	prev, hadPrev, prevGone, brought := p.containerChange(imgName)
	if hadPrev {
		prev, _ = p.tagVersions(prev, labelled)
	}
	moved := hadPrev && !imageChanged
	movedVersion := moved && prev.version != "" && current.version != "" && prev.version != current.version
	movedBuilt := moved && prev.built != "" && current.built != "" && prev.built != current.built
	if movedVersion {
		version = []infoPart{{prev.version, p.versionURL(imgName, prev)}, {" → ", ""}, {current.version, p.versionURL(imgName, current)}}
	}
	if movedBuilt {
		built = []infoPart{{prev.built, ""}, {" → ", ""}, {current.built, ""}}
	}

	type field struct {
		label string
		value []infoPart
	}
	fields := []field{{"version", version}, {"built", built}}
	// arrived marks what came with nothing to compare to, a first pull's or a
	// container's whose old image is gone: an arrow before it to show the change.
	arrived := func(v infoPart) []infoPart {
		if v.text == "" {
			return []infoPart{v} // nothing to show
		}
		return []infoPart{{"→ ", ""}, v}
	}
	// withBuilt is one line for a version that didn't change: the version, its build
	// date (or the date's change) in brackets after it; just the build date for an
	// image with no version label. A changed version keeps two lines: with both dates
	// as well, one line would be too wide.
	withBuilt := func(v, b []infoPart) []field {
		switch {
		case current.version == "":
			return []field{{"built", b}}
		case current.built == "":
			return []field{{"version", v}}
		}
		parts := append(slices.Clone(v), infoPart{" (", ""})
		parts = append(append(parts, b...), infoPart{")", ""})
		return []field{{"version", parts}}
	}
	update := p.statusUpdateValue(imgName) // status: a newer image for its tag, not pulled
	switch {
	case verbose:
		fields = append(fields, field{"digest", []infoPart{{current.digest, ""}}}, field{"source", []infoPart{{current.source, current.source}}})
	case (pulled && !hadBefore || prevGone && !imageChanged) && current.version == "":
		fields = []field{{"built", arrived(built[0])}}
	case pulled && !hadBefore, prevGone && !imageChanged:
		fields = withBuilt(arrived(version[0]), built)
	case imageChanged && !versionChanged, moved && !movedVersion:
		fields = withBuilt(version, built) // rebuilt under the same version
	case imageChanged, moved:
		// A new version: version and build date each old → new, on two lines.
	case brought:
		fields = withBuilt(version, built) // the version it now runs
	case update != nil:
		fields = withBuilt(version, built) // the version it runs, above the update
	default:
		return nil
	}
	if update != nil {
		fields = append(fields, field{"update", update})
	}
	labelW := 0 // the widest label shown, so the values line up
	for _, f := range fields {
		if f.value[0].text != "" {
			labelW = max(labelW, len(f.label))
		}
	}
	var lines []string
	for _, f := range fields {
		if f.value[0].text != "" {
			lines = append(lines, p.infoLine(f.label, labelW, f.value, termW))
		}
	}
	return lines
}

// safeURL returns raw as an http or https URL with its characters encoded, so a link
// target from an image label can't carry anything the link markup would read as its own;
// "" for anything else, and for "".
func safeURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https" {
		return ""
	}
	// String encodes the path and fragment but keeps the query as given.
	u.RawQuery = queryMarkupEscaper.Replace(u.RawQuery)
	return u.String()
}

// queryMarkupEscaper percent-encodes the characters link markup reads.
var queryMarkupEscaper = strings.NewReplacer("{", "%7B", "}", "%7D", "|", "%7C", "[", "%5B", "]", "%5D")

// infoLine returns one info line: an "i" marker and Info in the status column, then
// label: value one step in under image:, all but the value in DockerInfo, the value
// padded to start labelW past the label's start. Each part of the value is linked to its
// url when it has one (the URL style), else dim, except a version, build date, digest,
// image ID or update, which are in the Version style linked or not: the hyperlink code underlines a
// clickable one. A value too long for termW is cut: still linked when it
// is a single linked part (a source URL), else dim and unlinked.
func (p *consoleEventProcessor) infoLine(label string, labelW int, value []infoPart, termW int) string {
	const icon, word = "i", "Info" // a plain i: the info sign isn't in every terminal font
	prefix := globalIndent + "{{|DockerInfo|}}" + icon + "{{[-]}} {{|DockerInfo|}}" + word + "{{[-]}}" +
		strutil.Repeat(" ", sectionStatusW-utf8.RuneCountInString(word)) +
		strutil.Repeat(" ", 3*sectionChildIndentW) + "{{|DockerInfo|}}" + label + "{{[-]}}{{|DockerColon|}}:{{[-]}} " +
		strutil.Repeat(" ", max(labelW-len(label), 0))
	room := max(termW-timerReserveW-summaryHeaderIndentW-utf8.RuneCountInString(semstyle.ToPlain(prefix)), minDetailW)
	// A version, build date, digest, image ID or update is in the Version style, so the
	// block reads as Info labels and cyan values; the separators between them stay dim, a
	// source link is in the URL style.
	valued := label == "version" || label == "built" || label == "digest" || label == "id" || label == "update"
	var plain strings.Builder
	for i := range value {
		value[i].text = stripControl(value[i].text)
		value[i].url = safeURL(value[i].url)
		plain.WriteString(value[i].text)
	}
	if utf8.RuneCountInString(plain.String()) > room {
		if len(value) == 1 && value[0].url != "" {
			return prefix + console.FormatLink("URL", cutRunes(plain.String(), room), value[0].url)
		}
		if valued {
			return prefix + "{{|Version|}}" + cutRunes(plain.String(), room) + "{{[-]}}"
		}
		return prefix + "{{[::D]}}" + cutRunes(plain.String(), room) + "{{[-]}}"
	}
	out := prefix
	for _, part := range value {
		switch trimmed := strings.TrimSpace(part.text); {
		case valued && trimmed != "→" && trimmed != "(" && trimmed != ")":
			out += console.FormatLink("Version", part.text, part.url) // underlined by the link code when clickable
		case part.url != "":
			out += console.FormatLink("URL", part.text, part.url)
		default:
			out += "{{[::D]}}" + part.text + "{{[-]}}"
		}
	}
	return out
}

// layersLine returns the layers: line under an image at -vv: the layers'
// overall state in the status column, then a count of them by state.
func (p *consoleEventProcessor) layersLine(layers []*consoleTask) string {
	var cached, downloaded, active, failed, interrupted int
	for _, t := range layers {
		switch {
		case t.status == api.Error:
			failed++
		case t.interrupted:
			interrupted++ // a layer the run was cut short of is not a download
		case !t.completed():
			active++
		case t.text == "Already exists":
			cached++
		default:
			downloaded++
		}
	}
	ic := p.icons()
	var icon, word, style string
	switch {
	case failed > 0:
		icon, word, style = "{{|DockerMarkerError|}}"+ic.error+"{{[-]}}", "Failed", "{{|DockerStatusFail|}}"
	case active > 0:
		icon, word, style = p.activeSpinnerTag(ic.spinner), "Pulling", "{{|DockerStatusActive|}}"
	case interrupted > 0:
		icon, word, style = "{{|DockerMarkerWarn|}}"+ic.warn+"{{[-]}}", interruptedText, "{{|DockerStatusWarn|}}"
	case downloaded > 0:
		icon, word, style = "{{|DockerMarkerDone|}}"+ic.done+"{{[-]}}", "Downloaded", detailFinalTag
	default:
		icon, word, style = "{{|DockerMarkerDone|}}"+ic.done+"{{[-]}}", "Cached", detailFinalTag
	}
	var counts []string
	for _, c := range []struct {
		n    int
		what string
	}{{failed, "failed"}, {active, "pulling"}, {interrupted, "interrupted"}, {downloaded, "downloaded"}, {cached, "cached"}} {
		if c.n > 0 {
			counts = append(counts, fmt.Sprintf("%d %s", c.n, c.what))
		}
	}
	return globalIndent + icon + " " + style + word + "{{[-]}}" +
		strutil.Repeat(" ", max(sectionStatusW-utf8.RuneCountInString(word), 1)) +
		strutil.Repeat(" ", 3*sectionChildIndentW) + "{{|DockerDetailLabel|}}layers{{[-]}}{{|DockerColon|}}:{{[-]}} " +
		"{{[::D]}}" + strings.Join(counts, ", ") + "{{[-]}}"
}
