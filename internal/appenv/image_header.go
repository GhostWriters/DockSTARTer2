package appenv

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/strutil"
)

// requiredVarRegex matches ${VAR?}, which the header shows as ${VAR}.
var requiredVarRegex = regexp.MustCompile(`\$\{([A-Za-z0-9_]+)\?\}`)

// serviceImage is one service of an arch file and its image.
type serviceImage struct {
	service, image string
}

// archFileImages returns the services in the compose file at path, in file
// order, with their images, ${VAR?} shown as ${VAR}. Nil if it can't be read.
func archFileImages(path string) []serviceImage {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var doc yaml.Node
	if yaml.Unmarshal(data, &doc) != nil || len(doc.Content) == 0 {
		return nil
	}
	services := mappingValue(doc.Content[0], "services")
	if services == nil || services.Kind != yaml.MappingNode {
		return nil
	}
	var images []serviceImage
	for i := 0; i+1 < len(services.Content); i += 2 {
		if image := mappingValue(services.Content[i+1], "image"); image != nil {
			images = append(images, serviceImage{services.Content[i].Value, requiredVarRegex.ReplaceAllString(image.Value, "$${$1}")})
		}
	}
	return images
}

// mappingValue returns key's value in mapping node, or nil.
func mappingValue(node *yaml.Node, key string) *yaml.Node {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i+1]
		}
	}
	return nil
}

// imageChoice is one image an app can run: the template's default or a variant.
type imageChoice struct {
	label    string
	selected bool
	images   []serviceImage
}

// imageHeaderLines returns the "### Image:" heading lines for appName: what each
// of its image sources runs on this host's arch, with "*" on the one source picks
// (blank is the default), or one line for an app without variants. service, when
// set, keeps only that service. Nil when no image source has an arch file for
// this host.
func imageHeaderLines(ctx context.Context, appName, source, service string) []string {
	arch := config.HostArch()
	keep := func(images []serviceImage) []serviceImage {
		if service == "" {
			return images
		}
		return slices.DeleteFunc(slices.Clone(images), func(s serviceImage) bool { return s.service != service })
	}
	fileImages := func(suffix string) []serviceImage {
		file, err := AppInstanceFile(ctx, appName, suffix)
		if err != nil || file == "" {
			return nil
		}
		return keep(archFileImages(file))
	}

	var choices []imageChoice
	defaultImages := fileImages("*." + arch + ".yml")
	if len(defaultImages) > 0 {
		choices = append(choices, imageChoice{"Default", source == "", defaultImages})
	}
	matches, _ := filepath.Glob(filepath.Join(TemplateFolder(appName), "*."+arch+"-*.yml"))
	var values []string
	for _, m := range matches {
		name := strings.TrimSuffix(filepath.Base(m), ".yml")
		values = append(values, name[strings.LastIndex(name, "-")+1:])
	}
	slices.Sort(values)
	for _, v := range values {
		if images := fileImages("*." + arch + "-" + v + ".yml"); len(images) > 0 {
			choices = append(choices, imageChoice{v, source == v, images})
		}
	}

	// serviceLines lists images, one per service, names aligned, after indent.
	serviceLines := func(indent string, images []serviceImage) []string {
		width := 0
		for _, s := range images {
			width = max(width, len(s.service))
		}
		var lines []string
		for _, s := range images {
			lines = append(lines, "### "+indent+s.service+":"+strutil.Repeat(" ", width-len(s.service)+1)+s.image)
		}
		return lines
	}

	if len(choices) == 0 {
		return nil
	}
	if len(choices) == 1 && choices[0].label == "Default" {
		if len(defaultImages) == 1 {
			return []string{"### Image: " + defaultImages[0].image}
		}
		return append([]string{"### Image:"}, serviceLines("   ", defaultImages)...)
	}

	width := 0
	for _, c := range choices {
		width = max(width, len(c.label))
	}
	lines := []string{"### Image:"}
	for _, c := range choices {
		mark := "  "
		if c.selected {
			mark = "* "
		}
		label := "   " + mark + c.label + ":"
		if len(c.images) == 1 {
			lines = append(lines, "### "+label+strutil.Repeat(" ", width-len(c.label)+1)+c.images[0].image)
			continue
		}
		lines = append(lines, "### "+label)
		lines = append(lines, serviceLines("       ", c.images)...)
	}
	return lines
}

// imageHeaderService returns the compose service a var file pattern is for, as
// imageHeaderLines takes it: "immich__4k-postgres" for a per-service file
// (".env.app.*___postgres"), or "" for a file covering the whole app.
func imageHeaderService(appName, varFileSuffix string) string {
	_, svc, ok := strings.Cut(varFileSuffix, "___")
	if !ok || svc == "" {
		return ""
	}
	return strings.ToLower(appName) + "-" + strings.ToLower(svc)
}
