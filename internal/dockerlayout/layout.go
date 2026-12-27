package dockerlayout

import (
	"slices"
	"strconv"
	"strings"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/strutil"
)

// StyleServiceName returns a semstyle tag string for a compose service name, in
// style when given, else UserTemplate for a service from a user template, App
// for a bundled app and UserApp for anything else. A bundled app's name is
// wrapped in a hyperlink to its dockstarter.com docs page (see appenv.AppURL)
// whatever the style. Callers must convert to ANSI with semstyle.ToANSI when
// ready to output.
func StyleServiceName(svc string, style ...string) string {
	url := appenv.AppURL(svc)
	tag := "App"
	switch {
	case appenv.IsUserTemplateCached(svc):
		tag = "UserTemplate"
	case url == "":
		tag = "UserApp"
	}
	if len(style) > 0 {
		tag = style[0]
	}
	return console.FormatLink(tag, svc, url)
}

// KindStyle returns the style tag name of a kind of row's count in the summary: the
// kinds that are top-level elements of the compose file (services, networks, volumes,
// models, jobs, and the containers and orphans beside them) share one, App, as they
// sit at one level; images, which are not, DockerImage. noun is the singular or plural.
func KindStyle(noun string) string {
	if noun == "image" || noun == "images" {
		return "DockerImage"
	}
	return "App"
}

// TitleStyle returns the style tag name of a kind's titles: its items' color at high
// intensity and bold, so a title differs from items that are bold themselves.
func TitleStyle(noun string) string {
	if KindStyle(noun) == "DockerImage" {
		return "DockerTitleImage"
	}
	return "DockerTitle"
}

// Title returns text as a title of the kind noun names, underlined too when names are
// folded onto its line (folded), which a link's underline alone is not.
func Title(noun, text string, folded bool) string {
	attr := ""
	if folded {
		attr = "{{[::U]}}"
	}
	return "{{|" + TitleStyle(noun) + "|}}" + attr + text + "{{[-]}}"
}

// Label returns a kind of row's label (N services:): its count and noun as a Title and
// the colon after; folded when names follow it on the same line.
func Label(count int, noun string, folded bool) string {
	return Title(noun, strconv.Itoa(count)+" "+noun, folded) + "{{|DockerColon|}}:{{[-]}}"
}

// Layout primitive widths — shared by compose and prune display.
// Change these to adjust the column grid for all Docker output.
const (
	GlobalIndentW        = 1  // left margin for all lines
	IconW                = 1  // width of a spinner/status icon character
	SpaceW               = 1  // single separator space between icon and status
	SectionStatusTextW   = 12 // max status text width ("Start Failed")
	SectionStatusGutterW = 1  // spaces after status text before next column
	SectionStatusW       = SectionStatusTextW + SectionStatusGutterW
	SectionChildIndentW  = 2 // extra indent per nesting level (matches YAML convention)
	ImageLabelTextW      = 7 // visible width of "image: "
	TimerGutterW         = 1 // spaces between rightmost content column and timer

	// Derived column positions.
	SectionHeaderIndent = GlobalIndentW + IconW + SpaceW + SectionStatusW
	ImageLabelW         = 2*SectionChildIndentW + ImageLabelTextW
)

// Verbosity levels for the compose and prune displays (console.VerboseLevel).
const (
	VerboseDetails = 1 // -v: image details, and every dependency and health check line
	VerboseLayers  = 2 // -vv: image layers too
)

// Indents of those widths.
var (
	GlobalIndent       = strutil.Repeat(" ", GlobalIndentW)
	SectionChildIndent = strutil.Repeat(" ", SectionChildIndentW)
)

// AbbreviateStatus shortens verbose Docker status strings to compact display labels.
// Both compose and prune use this so renaming a status is a single change.
func AbbreviateStatus(text string) string {
	switch text {
	case "Pulling fs layer":
		return "Pulling fs"
	case "Download complete", "Pull complete":
		return "Downloaded"
	case "Already exists":
		return "Cached"
	case "Verifying Checksum":
		return "Verifying"
	}
	return text
}

// imageRegistries are those whose images have a page at the image's own address.
var imageRegistries = []string{"ghcr.io", "lscr.io", "mcr.microsoft.com", "quay.io", "registry.k8s.io"}

// splitImage splits an image's name into its registry, "" for Docker Hub, and the rest.
func splitImage(name string) (registry, path string) {
	first, rest, ok := strings.Cut(name, "/")
	if !ok || !strings.ContainsAny(first, ".:") && first != "localhost" {
		return "", name
	}
	if first == "docker.io" || first == "index.docker.io" {
		return "", rest
	}
	return first, rest
}

// imageRefURL returns the address of the page for an image, without a tag, or "" if its
// registry isn't one that is known to have them.
func imageRefURL(name string) string {
	registry, path := splitImage(name)
	if rest, ok := strings.CutPrefix(path, "linuxserver/"); ok && registry == "lscr.io" {
		return "https://docs.linuxserver.io/images/docker-" + rest + "/"
	}
	if rest, ok := strings.CutPrefix(path, "hotio/"); ok {
		return "https://hotio.dev/containers/" + rest
	}
	switch {
	case slices.Contains(imageRegistries, registry):
		return "https://" + name
	case registry != "":
		return ""
	}
	if official, ok := strings.CutPrefix(path, "library/"); ok || !strings.Contains(path, "/") {
		return "https://hub.docker.com/_/" + official
	}
	return "https://hub.docker.com/r/" + path
}

// ImageTagURL returns the address of the page for a tag of an image, or "" if there's
// none. For the registries in imageRegistries it's GitHub's package page, which takes a
// tag, though that isn't documented; nor is Docker Hub's page for a tag's layers.
func ImageTagURL(name, tag string) string {
	registry, path := splitImage(name)
	switch {
	case registry == "lscr.io" && strings.HasPrefix(path, "linuxserver/"):
		return "https://hub.docker.com/layers/" + path + "/" + tag
	case slices.Contains(imageRegistries, registry):
		return "https://" + name + "?tag=" + tag
	case registry != "" || strings.HasPrefix(path, "hotio/"):
		// Hotio's images aren't on Docker Hub.
		return ""
	case !strings.Contains(path, "/"):
		path = "library/" + path
	}
	return "https://hub.docker.com/layers/" + path + "/" + tag
}

// StyleImageRef returns an image reference with style tags: its name and its tag in the
// colors for those, each a link to its page if there's one. In a digest the hash is what
// stands out.
func StyleImageRef(ref string) string {
	if digest, ok := strings.CutPrefix(ref, "sha256:"); ok {
		return "{{|DockerTag|}}sha256:{{[-]}}{{|DockerImage|}}" + digest + "{{[-]}}"
	}
	if name, digest, ok := strings.Cut(ref, "@"); ok {
		return StyleImageRef(name) + "{{|DockerColon|}}@{{[-]}}" + StyleImageRef(digest)
	}
	// A colon before a slash is that of the registry's port.
	name, tag := ref, ""
	if i := strings.LastIndex(ref, ":"); i > strings.LastIndex(ref, "/") {
		name, tag = ref[:i], ref[i+1:]
	}
	styled := console.FormatLink("DockerImage", name, imageRefURL(name))
	if tag != "" {
		styled += "{{|DockerColon|}}:{{[-]}}" + console.FormatLink("DockerTag", tag, ImageTagURL(name, tag))
	}
	return styled
}
