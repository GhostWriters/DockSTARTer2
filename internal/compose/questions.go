package compose

import (
	"strings"

	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/version"
)

// commandText is how a command's question and notices are worded: ask or doing, then
// some with the apps it was given, or all without any.
type commandText struct {
	ask, doing string
	some, all  string // some has %s for the apps
}

var commandTexts = map[string]commandText{
	"create":      {"Create", "Creating", " containers for: %s", " containers for all enabled services"},
	"down":        {"Stop and remove", "Stopping and removing", ": %s", " containers and networks created by {{|ApplicationName|}}" + version.ApplicationName + "{{[-]}}"},
	"kill":        {"Force stop", "Force stopping", ": %s", " all running containers"},
	"merge":       {"Merge", "Merging", "", " enabled app templates to '%s'"},
	"pause":       {"Pause", "Pausing", ": %s", " all running containers"},
	"pull":        {"Pull", "Pulling", " the latest images for: %s", " the latest images for all enabled services"},
	"restart":     {"Restart", "Restarting", ": %s", " all stopped and running containers"},
	"rm":          {"Remove", "Removing", " stopped containers for: %s", " stopped containers"},
	"run":         {"Run", "Running", " job: %s", ""},
	"start":       {"Start", "Starting", ": %s", " all stopped containers"},
	statusCommand: {"Check", "Checking", " the status of: %s", " the status of all enabled services"},
	"stop":        {"Stop", "Stopping", ": %s", " all running services"},
	"unpause":     {"Unpause", "Unpausing", ": %s", " all paused containers"},
	"up":          {"Start", "Starting", ": %s", " containers for all enabled services"},
	"update":      {"Update and start", "Updating and starting", ": %s", " containers for all enabled services"},
}

// commandTextFor returns command's wording, with what it acts on in both some and all.
// apps is ready to show, and so is composeFile, the file that a merge writes.
func commandTextFor(command, apps, composeFile string) (question, yesNotice, noNotice string) {
	if command == "generate" {
		command = "merge"
	}
	t := commandTexts[command]
	object := t.all
	if command == "merge" {
		object = strings.Replace(t.all, "%s", composeFile, 1)
	} else if apps != "" {
		object = strings.Replace(t.some, "%s", apps, 1)
	}
	return t.ask + object + "?", t.doing + object + ".", "Not " + strings.ToLower(t.doing[:1]) + t.doing[1:] + object + "."
}

// YesNotice returns the line that says what command is about to do, for the apps named
// in apps, or for all of them when it's empty.
func YesNotice(command, apps string) string {
	_, notice, _ := commandTextFor(command, apps, constants.ComposeFileName)
	return notice
}
