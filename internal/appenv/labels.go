package appenv

import (
	"context"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"go.yaml.in/yaml/v4"

	"DockSTARTer2/internal/console"
)

// appLabels is what an app's labels.yml says about it.
type appLabels struct {
	niceName    string
	displayName string
	description string
	deprecated  bool
}

// labelsCache has the labels of each app, by its name in lowercase, with what tells
// whether their file has changed.
var labelsCache sync.Map

type cachedLabels struct {
	file   string
	time   time.Time
	size   int64
	labels appLabels
}

// labelsOf returns appName's labels, zero ones if it has none.
func labelsOf(appName string) appLabels {
	if !validInstanceFolder.MatchString(appName) {
		return appLabels{}
	}
	file := TemplateFile(appName, "*.labels.yml")
	info, err := os.Stat(file)
	if err != nil {
		return appLabels{}
	}
	key := strings.ToLower(appName)
	if v, ok := labelsCache.Load(key); ok {
		if c := v.(cachedLabels); c.file == file && c.time.Equal(info.ModTime()) && c.size == info.Size() {
			return c.labels
		}
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return appLabels{}
	}
	labels := parseLabels([]byte(instantiate(string(data), appName)))
	labelsCache.Store(key, cachedLabels{file: file, time: info.ModTime(), size: info.Size(), labels: labels})
	return labels
}

// parseLabels returns what the labels in a compose file say: of its services, sorted by
// name, the first one that has a label counts.
func parseLabels(data []byte) appLabels {
	var doc struct {
		Services map[string]struct {
			Labels map[string]string `yaml:"labels"`
		} `yaml:"services"`
	}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return appLabels{}
	}
	find := func(label string) string {
		for _, name := range slices.Sorted(maps.Keys(doc.Services)) {
			if value, ok := doc.Services[name].Labels["com.dockstarter.appinfo."+label]; ok {
				return strings.Trim(value, `"' `)
			}
		}
		return ""
	}
	return appLabels{
		niceName:    find("nicename"),
		displayName: find("displayname"),
		description: find("description"),
		deprecated:  strings.EqualFold(find("deprecated"), "true"),
	}
}

// IsAppDeprecated reports whether an app's labels say it's deprecated.
func IsAppDeprecated(_ context.Context, appName string) bool { return labelsOf(appName).deprecated }

// GetNiceName returns an app's name as it's written, from its labels, or else made from
// appName.
func GetNiceName(_ context.Context, appName string) string {
	if name := labelsOf(appName).niceName; name != "" {
		return name
	}
	parts := strings.Split(appName, "__")
	for i, part := range parts {
		parts[i] = CapitalizeFirstLetter(part)
	}
	return strings.Join(parts, " ")
}

// GetDisplayName returns an app's name for people to read, such as "Home Assistant": the
// one from its .meta.toml file or its labels, or else its nice name, which is the one for
// commands.
// A named instance always has its nice name, such as "HomeAssistant__Test".
func GetDisplayName(ctx context.Context, appName string) string {
	if AppNameToInstanceName(appName) == "" {
		if meta, err := LoadAppMeta(ctx, appName); err == nil && meta != nil && meta.App.DisplayName != "" {
			return meta.App.DisplayName
		}
		if name := labelsOf(appName).displayName; ValidDisplayName(name) {
			return name
		}
	}
	return GetNiceName(ctx, appName)
}

// MissingDescription is the description of an app whose template has none.
const MissingDescription = "! Missing description !"

// GetDescription returns the description of an app, which is user defined if envFile
// doesn't have its __ENABLED variable. It can have style tags.
func GetDescription(ctx context.Context, appName, envFile string) string {
	return describe(ctx, appName, IsAppUserDefined(ctx, appName, envFile))
}

// GetDescriptionFromLines is GetDescription for lines of a .env file.
func GetDescriptionFromLines(ctx context.Context, appName string, lines []string) string {
	return describe(ctx, appName, IsAppUserDefinedFromLines(ctx, appName, lines))
}

// GetDescriptionFromTemplate returns the description of an app that may not be added.
func GetDescriptionFromTemplate(ctx context.Context, appName string) string {
	return describe(ctx, appName, !IsAppBuiltIn(appName))
}

func describe(ctx context.Context, appName string, userDefined bool) string {
	if userDefined {
		return "{{|UserApp|}}" + console.Literal(GetNiceName(ctx, appName)) + "{{[-]}} is a user defined application"
	}
	if meta, err := LoadAppMeta(ctx, appName); err == nil && meta != nil && meta.App.Description != "" {
		return meta.App.Description
	}
	if description := labelsOf(appName).description; description != "" {
		return console.Literal(description)
	}
	return MissingDescription
}
