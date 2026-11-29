package compose

import (
	"context"
	"strings"
	"testing"

	"DockSTARTer2/internal/dockerlayout"
)

const sonarrImg = "lscr.io/x/sonarr:develop"

// newStaleTestProcessor returns a status processor for three instances of one image,
// all running: sonarr__4k and sonarr__alt on the image on disk (ls213), sonarr on an
// older one (ls212), pulled over but not recreated.
func newStaleTestProcessor() *consoleEventProcessor {
	p := NewConsoleEventProcessor(context.Background(), nil, statusCommand,
		map[string][]string{sonarrImg: {"sonarr", "sonarr__4k", "sonarr__alt"}}, []string{sonarrImg},
		map[string]string{}, "proj", false, 0, true, nil, nil).(*consoleEventProcessor)
	p.preRun = map[string]string{"sonarr": "running", "sonarr__4k": "running", "sonarr__alt": "running"}
	p.imageMetaBefore[sonarrImg] = imageMeta{id: "sha256:new", version: "5.0.0-ls213", built: "2026-11-27 22:51:28", digest: "sha256:6046"}
	p.preRunImage = map[string]string{"sonarr": "sha256:old", "sonarr__4k": "sha256:new", "sonarr__alt": "sha256:new"}
	p.prevMeta = map[string]imageMeta{"sonarr": {id: "sha256:old", version: "5.0.0-ls212", built: "2026-11-22 21:53:44", digest: "sha256:c8c4"}}
	p.prevGone = map[string]bool{}
	p.finished, p.succeeded, p.statusChecked = true, true, true
	return p
}

// A service running an older image than the one on disk shows its block, with the
// version it runs and the image on disk as an update "on disk"; the instances on the
// image on disk stay folded. Without one, nothing changes.
func TestStatusShowsStaleImages(t *testing.T) {
	p := newStaleTestProcessor()
	got := renderPlain(p, 0)
	if !strings.Contains(got, "Running          sonarr:") || !strings.Contains(got, "image: "+sonarrImg) ||
		!strings.Contains(got, "version: 5.0.0-ls212 (2026-11-22 21:53:44)") ||
		!strings.Contains(got, "update:  5.0.0-ls213 (2026-11-27 22:51:28, on disk)") ||
		!strings.Contains(got, "Running          2 services: sonarr__4k, sonarr__alt") {
		t.Errorf("display =\n%s\nwant sonarr's block with its older version and the image on disk, the others folded", got)
	}

	// -v: each group its own block, the older one's version, built and digest each on a
	// line, as the other blocks show theirs.
	got = renderPlain(p, dockerlayout.VerboseDetails)
	if !strings.Contains(got, "version: 5.0.0-ls212\n") || !strings.Contains(got, "built:   2026-11-22 21:53:44") ||
		!strings.Contains(got, "digest:  sha256:c8c4") || !strings.Contains(got, "sha256:6046") ||
		strings.Count(got, "image: "+sonarrImg) != 2 {
		t.Errorf("-v display =\n%s\nwant two blocks, the older one with version, built and digest lines", got)
	}
	// Its tag moved on, the older image has no digest: its ID cut short instead.
	p.prevMeta["sonarr"] = imageMeta{id: "sha256:" + strings.Repeat("c", 64), version: "5.0.0-ls212", built: "2026-11-22 21:53:44"}
	p.preRunImage["sonarr"] = "sha256:" + strings.Repeat("c", 64)
	if got := renderPlain(p, dockerlayout.VerboseDetails); !strings.Contains(got, "id:      sha256:cccccccccccc") || strings.Contains(got, "digest:  \n") {
		t.Errorf("-v display =\n%s\nwant an id line in place of the missing digest", got)
	}
	p = newStaleTestProcessor()

	// A newer image on the registry too: its update line after the one on disk.
	p.imageUpdates = map[string]string{sonarrImg: "sha256:" + strings.Repeat("d", 64)}
	p.digestVersions["sha256:"+strings.Repeat("d", 64)] = "5.0.0-ls214"
	got = renderPlain(p, 0)
	onDisk, registry := strings.Index(got, "5.0.0-ls213 (2026-11-27 22:51:28, on disk)"), strings.Index(got, "update:  5.0.0-ls214 (not pulled)")
	if onDisk < 0 || registry < onDisk {
		t.Errorf("display =\n%s\nwant the on disk update, then the registry's", got)
	}
	p.imageUpdates = nil

	// Images with no version label: the build date it runs, and the update named by its
	// digest cut short, as a registry update is.
	nv := newStaleTestProcessor()
	nv.imageMetaBefore[sonarrImg] = imageMeta{id: "sha256:new", built: "2026-11-27 22:51:28", digest: "sha256:" + strings.Repeat("6", 64)}
	nv.prevMeta["sonarr"] = imageMeta{id: "sha256:old", built: "2026-11-22 21:53:44", digest: "sha256:c8c4"}
	if got := renderPlain(nv, 0); !strings.Contains(got, "built:  2026-11-22 21:53:44") ||
		!strings.Contains(got, "update: sha256:666666666666 (2026-11-27 22:51:28, on disk)") || strings.Contains(got, "version:") {
		t.Errorf("display =\n%s\nwant a built line and the update named by its digest", got)
	}

	// The older image removed since.
	p.prevMeta = map[string]imageMeta{}
	p.prevGone = map[string]bool{"sonarr": true}
	if got := renderPlain(p, 0); !strings.Contains(got, "version: image removed") || !strings.Contains(got, "update:  5.0.0-ls213 (2026-11-27 22:51:28, on disk)") {
		t.Errorf("display =\n%s\nwant the older image as removed", got)
	}

	// All on the image on disk: folded together, as before.
	p = newStaleTestProcessor()
	p.preRunImage["sonarr"] = "sha256:new"
	p.prevMeta = map[string]imageMeta{}
	if got := renderPlain(p, 0); !strings.Contains(got, "3 services: sonarr, sonarr__4k, sonarr__alt") || strings.Contains(got, "image:") || strings.Contains(got, "on disk") {
		t.Errorf("display =\n%s\nwant the three folded, no image lines", got)
	}
}

// Blocks follow the order of their first service, whether they show for an older
// image or an update; the folded line of the rest comes last.
func TestStatusStaleBlocksInNameOrder(t *testing.T) {
	p := NewConsoleEventProcessor(context.Background(), nil, statusCommand,
		map[string][]string{sonarrImg: {"sonarr", "sonarr__4k"}, webImg: {"autopulse"}, dbImg: {"audiobookshelf"}}, []string{dbImg, webImg, sonarrImg},
		map[string]string{}, "proj", false, 0, true, nil, nil).(*consoleEventProcessor)
	p.preRun = map[string]string{"sonarr": "running", "sonarr__4k": "running", "autopulse": "running", "audiobookshelf": "running"}
	p.imageMetaBefore[sonarrImg] = imageMeta{id: "sha256:new", version: "ls213"}
	p.imageMetaBefore[webImg] = imageMeta{digest: "sha256:" + strings.Repeat("a", 64)}
	p.imageMetaBefore[dbImg] = imageMeta{}
	p.preRunImage = map[string]string{"sonarr": "sha256:old", "sonarr__4k": "sha256:new"}
	p.prevMeta = map[string]imageMeta{"sonarr": {id: "sha256:old", version: "ls212"}}
	p.prevGone = map[string]bool{}
	p.imageUpdates = map[string]string{webImg: "sha256:" + strings.Repeat("b", 64)}
	p.finished, p.succeeded, p.statusChecked = true, true, true
	// Folded: the blocks in name order, then the line of the rest.
	got := renderPlain(p, 0)
	a, s, fold := strings.Index(got, "autopulse:"), strings.Index(got, "sonarr:"), strings.Index(got, "2 services: audiobookshelf, sonarr__4k")
	if a < 0 || s < a || fold < s {
		t.Errorf("display =\n%s\nwant autopulse, sonarr, then the folded line", got)
	}
	// -v: every block in name order.
	got = renderPlain(p, dockerlayout.VerboseDetails)
	ab, a, s, s4 := strings.Index(got, "audiobookshelf:"), strings.Index(got, "autopulse:"), strings.Index(got, "sonarr:"), strings.Index(got, "sonarr__4k:")
	if ab < 0 || a < ab || s < a || s4 < s {
		t.Errorf("-v display =\n%s\nwant audiobookshelf, autopulse, sonarr, then sonarr__4k", got)
	}
}

// All instances on the same older image unfold together, as one group.
func TestStatusShowsStaleGroupTogether(t *testing.T) {
	p := newStaleTestProcessor()
	for _, svc := range []string{"sonarr__4k", "sonarr__alt"} {
		p.preRunImage[svc] = "sha256:old"
		p.prevMeta[svc] = p.prevMeta["sonarr"]
	}
	got := renderPlain(p, 0)
	if !strings.Contains(got, "3 services: sonarr, sonarr__4k, sonarr__alt") || strings.Count(got, "image: "+sonarrImg) != 1 || strings.Count(got, ", on disk)") != 1 {
		t.Errorf("display =\n%s\nwant one block for the three, with one on disk update", got)
	}
}

// Other commands keep an image's services together.
func TestSplitByImageOnlyUnderStatus(t *testing.T) {
	p := newStaleTestProcessor()
	svcs := []string{"sonarr", "sonarr__4k", "sonarr__alt"}
	if got := p.splitByImage(svcs); len(got) != 2 || got[0][0] != "sonarr" || len(got[1]) != 2 {
		t.Errorf("status split = %v, want sonarr, then the two on disk, by first name", got)
	}
	p.command = "up"
	if got := p.splitByImage(svcs); len(got) != 1 {
		t.Errorf("up split = %v, want one group", got)
	}
}
