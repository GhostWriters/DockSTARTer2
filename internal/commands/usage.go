package commands

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/GhostWriters/semstyle"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/update"
	"DockSTARTer2/internal/version"
)

const (
	// usageFallbackWidth is the terminal width usage wraps to without a terminal of
	// its own: redirected output, the log, a TUI session.
	usageFallbackWidth = 80
	// usageMaxTextWidth caps a description's text, so prose stays readable on a wide
	// terminal.
	usageMaxTextWidth = 100
	// usageTabWidth is the columns a tab takes, to the next tab stop.
	usageTabWidth = 8
)

// usageTermWidth returns the width usage wraps to: this process's terminal, or
// usageFallbackWidth without one or under the TUI, whose sessions have their own sizes.
var usageTermWidth = func() int {
	if console.IsTUIEnabled() {
		return usageFallbackWidth
	}
	if w, _, _ := console.GetTerminalSize(); w > 0 {
		return w
	}
	return usageFallbackWidth
}

// indentWidth returns the columns indent takes, each tab running to the next tab stop.
func indentWidth(indent string) int {
	col := 0
	for _, r := range indent {
		if r == '\t' {
			col += usageTabWidth - col%usageTabWidth
		} else {
			col++
		}
	}
	return col
}

// usageTextWidth returns the room for text after indent on a terminal termW wide,
// capped at usageMaxTextWidth.
func usageTextWidth(indent string, termW int) int {
	return max(min(termW-indentWidth(indent), usageMaxTextWidth), 20)
}

// paragraph word-wraps text (which may contain semstyle "{{|Tag|}}...{{[-]}}"
// markup) to the room usageTextWidth gives its indent on a terminal termW wide,
// and returns each resulting line prefixed with text's own leading indent ("\t"
// for a description, more for a hand-aligned line), so long prose stays
// indented instead of soft-wrapping unindented at the terminal's edge. A short
// text that already fits returns as a single line.
//
// Unlike strutil.WordWrapToSlice, this measures each word's *visible*
// width (via semstyle.StripTags) while keeping its tags intact in the
// output -- GetUsage's other callers (cmd/usage.go's ToANSI pass,
// logger.Display, parse.go's error path) all expect raw untranslated tags
// out of this function, so pre-converting to ANSI here (tempting, since
// lipgloss/x/ansi's Wordwrap already handles ANSI-aware measurement) would
// make this the only line in the whole file that skips the usual
// tags-in/ANSI-out pipeline, and risks a garbled double conversion or
// leftover escape codes wherever GetUsage's output ends up rendered plain.
func paragraph(text string, termW int) []string {
	words := strings.Fields(text)
	if len(words) == 0 {
		return nil
	}
	indent := text[:len(text)-len(strings.TrimLeft(text, " \t"))]
	if indent == "" {
		indent = "\t"
	}
	width := usageTextWidth(indent, termW)

	var lines []string
	currentLine := words[0]
	currentWidth := utf8.RuneCountInString(semstyle.StripTags(words[0]))
	for _, word := range words[1:] {
		wordWidth := utf8.RuneCountInString(semstyle.StripTags(word))
		if currentWidth+1+wordWidth > width {
			lines = append(lines, indent+currentLine)
			currentLine = word
			currentWidth = wordWidth
		} else {
			currentLine += " " + word
			currentWidth += 1 + wordWidth
		}
	}
	lines = append(lines, indent+currentLine)
	return lines
}

// PrintHelp prints usage information.
// If target is empty, prints global usage.
// If target is specified, prints usage for that specific flag/command.
func PrintHelp(ctx context.Context, target string) {
	logger.Display(ctx, GetUsage(target, false))
}

// GetUsage returns usage information as a string.
// If target is empty, returns global usage.
// If target is specified, returns usage for that specific flag/command.
func GetUsage(target string, noHeading bool) string {
	var sb strings.Builder
	termW := usageTermWidth()
	// printStr writes one entry's lines. Each description line (one tab, then
	// text) is a whole paragraph or list item, wrapped by paragraph(); write a
	// paragraph as one string and let it wrap. A hand-aligned line (extra
	// whitespace after the tab, e.g. the -M page list) is written as it is
	// while it fits, keeping its spacing, and wrapped at its own indent when it
	// doesn't. Header lines are written as they are.
	printStr := func(lines ...string) {
		for _, s := range lines {
			description := len(s) > 1 && s[0] == '\t'
			aligned := description && (s[1] == ' ' || s[1] == '\t')
			if description && (!aligned || utf8.RuneCountInString(semstyle.StripTags(s))-1 > usageTextWidth("\t", termW)) {
				for _, wrapped := range paragraph(s, termW) {
					sb.WriteString(wrapped + "\n")
				}
				continue
			}
			sb.WriteString(s + "\n")
		}
	}

	// Helper for header info
	appName := version.ApplicationName
	appCmd := version.CommandName

	// Track if we found a match for a specific target
	found := false

	// If target is empty, print intro
	if !noHeading {
		// Mimic the header section
		printStr(
			update.GetAppVersionDisplay(),
			update.GetTmplVersionDisplay(),
			update.GetComposeSdkVersionDisplay(),
			"",
			fmt.Sprintf("Usage: {{|UsageCommand|}}%s{{[-]}} [{{|UsageCommand|}}<Flags>{{[-]}}] [{{|UsageCommand|}}<Command>{{[-]}}] ...", appCmd),
			"",
			fmt.Sprintf("This is the main {{|ApplicationName|}}%s{{[-]}} application.", appName),
			"For regular usage you can run without providing any options.",
			"",
			"You may include multiple commands on the command-line, and they will be executed in",
			"the order given, only stopping on an error. Any flags included only apply to the",
			"following command, and get reset before the next command.",
			"",
			"Any command that takes a variable name, the variable will by default be looked for",
			"in the global '{{|UsageFile|}}.env{{[-]}}' file. If the variable name used is in form of '{{|UsageVar|}}app:var{{[-]}}', it",
			"will instead refer to the variable '{{|UsageVar|}}<var>{{[-]}}' in '{{|UsageFile|}}.env.app.<app>{{[-]}}'.  Some commands",
			"that take app names can use the form '{{|UsageApp|}}app:{{[-]}}' to refer to the same file.",
			"",
		)
		if target == "" {
			printStr(
				"Flags:",
				"",
			)
		}
	}

	// Flags section and Command section.
	showAll := target == ""

	match := func(opts ...string) bool {
		if showAll {
			return true
		}
		for _, o := range opts {
			if o == target {
				found = true
				return true
			}
		}
		return false
	}

	// Flags
	if match("-f", "--force") {
		printStr(
			"{{|UsageCommand|}}-f --force{{[-]}}",
			"	Force certain install/upgrade actions to run even if they would not be needed.",
		)
	}
	if match("-g", "--gui") {
		printStr(
			"{{|UsageCommand|}}-g --gui{{[-]}}",
			"	Use dialog boxes",
		)
	}
	if match("-v", "--verbose") {
		printStr(
			"{{|UsageCommand|}}-v --verbose{{[-]}}",
			"	Verbose. Give it again for more detail: {{|UsageCommand|}}-v{{[-]}} adds Docker image details and every dependency and health check line to compose output, {{|UsageCommand|}}-vv{{[-]}} adds image layers too. {{|UsageCommand|}}-v=N{{[-]}} or {{|UsageCommand|}}--verbose=N{{[-]}} (or {{|UsageCommand|}}:N{{[-]}}) sets the level to N, e.g. {{|UsageCommand|}}-v=2{{[-]}} is {{|UsageCommand|}}-vv{{[-]}} and {{|UsageCommand|}}-v=0{{[-]}} turns it off; a later {{|UsageCommand|}}-v{{[-]}} still adds one",
		)
	}
	if match("-x", "--debug") {
		printStr(
			"{{|UsageCommand|}}-x --debug{{[-]}}",
			"	Debug",
		)
	}
	if match("-y", "--yes") {
		printStr(
			"{{|UsageCommand|}}-y --yes{{[-]}}",
			"	Assume Yes for all prompts",
		)
	}
	if match("-F", "--follow") {
		printStr(
			"{{|UsageCommand|}}-F --follow{{[-]}}",
			"	Follow log output (used with {{|UsageCommand|}}--logs{{[-]}}) -- like other modifiers, must come before the command it modifies, e.g. {{|UsageCommand|}}-F --logs{{[-]}} {{|UsageApp|}}<container>{{[-]}}. Ctrl+C stops following and goes on to the next command.",
		)
	}
	if match("-D", "--deps") {
		printStr(
			"{{|UsageCommand|}}-D --deps{{[-]}}",
			"	Include everything the apps affect (used with {{|UsageCommand|}}-c{{[-]}}) -- for stop, kill, pause, unpause, rm, down and restart, the apps that depend on them (up and the like already include their dependencies). Must come before the command, e.g. {{|UsageCommand|}}-D -c stop{{[-]}} {{|UsageApp|}}<app>{{[-]}}",
		)
	}
	if match("--no-deps") {
		printStr(
			"{{|UsageCommand|}}--no-deps{{[-]}}",
			"	Act on the named apps only (used with {{|UsageCommand|}}-c{{[-]}}) -- no dependencies for up, update, create, start and pull, and no restart: true dependents for restart. Must come before the command, e.g. {{|UsageCommand|}}--no-deps -c up{{[-]}} {{|UsageApp|}}<app>{{[-]}}",
		)
	}

	if showAll && !noHeading {
		printStr(
			"",
			"CLI Commands:",
			"",
		)
	}

	// CLI Commands
	if match("-a", "--add") {
		printStr(
			"{{|UsageCommand|}}-a --add{{[-]}} {{|UsageApp|}}<app>{{[-]}} [{{|UsageApp|}}<app>{{[-]}} ...]{{[-]}}",
			"	Add the default variables for the app(s) specified",
		)
	}
	if match("-c", "--compose") {
		printStr(
			"{{|UsageCommand|}}-c --compose{{[-]}} < {{|UsageOption|}}pull{{[-]}} | {{|UsageOption|}}up{{[-]}} | {{|UsageOption|}}down{{[-]}} | {{|UsageOption|}}stop{{[-]}} | {{|UsageOption|}}start{{[-]}} | {{|UsageOption|}}restart{{[-]}} | {{|UsageOption|}}create{{[-]}} | {{|UsageOption|}}rm{{[-]}} | {{|UsageOption|}}kill{{[-]}} | {{|UsageOption|}}pause{{[-]}} | {{|UsageOption|}}unpause{{[-]}} | {{|UsageOption|}}update{{[-]}} > [{{|UsageApp|}}<app>{{[-]}} ...]{{[-]}}",
			"	Run docker compose commands. If no command is given, it does an '{{|UsageOption|}}update{{[-]}}'. The '{{|UsageOption|}}update{{[-]}}' command is the same as a '{{|UsageOption|}}pull{{[-]}}' followed by an '{{|UsageOption|}}up{{[-]}}'.",
			"	Filters pick the apps instead:",
			"	  {{|UsageApp|}}- sonarr{{[-]}}          every app but sonarr",
			"	  {{|UsageApp|}}- sonarr radarr{{[-]}}   every app but those two",
			"	  {{|UsageApp|}}radarr + sonarr{{[-]}}   just those two",
			"	A lone '{{|UsageApp|}}-{{[-]}}' or '{{|UsageApp|}}+{{[-]}}' takes the words after it, up to the next one, as a group; the groups apply left to right, starting from every app, '{{|UsageApp|}}-{{[-]}}' removing and '{{|UsageApp|}}+{{[-]}}' adding. Names in a group are a list, and '{{|UsageApp|}}service:sonarr{{[-]}}' is the same as '{{|UsageApp|}}sonarr{{[-]}}'. An app a '{{|UsageApp|}}-{{[-]}}' removed that the command would bring back as a dependency stops it; add {{|UsageCommand|}}--no-deps{{[-]}} to act on the filtered apps only.",
			"{{|UsageCommand|}}-c --compose{{[-]}} {{|UsageOption|}}run{{[-]}} {{|UsageApp|}}<job>{{[-]}}",
			"	Run a job from the compose files now, after starting its dependencies, and show its output",
			"{{|UsageCommand|}}-c --compose{{[-]}} {{|UsageOption|}}status{{[-]}} [{{|UsageApp|}}<app>{{[-]}} ...]{{[-]}}",
			"	Show the state of the services, networks, models and jobs without changing anything: each in the group of its state, with the state and log of any service crashing, failed to start or exited with an error, watched for a few seconds to catch a crash loop, what holds a port one couldn't bind, the services still running an older image than the one on disk for their tag, and the images whose registry has a newer image for their tag, without pulling it",
			"{{|UsageCommand|}}-c --compose{{[-]}} < {{|UsageOption|}}generate{{[-]}} | {{|UsageOption|}}merge{{[-]}} >{{[-]}}",
			"	Generates the '{{|UsageFile|}}docker-compose.yml{{[-]}}' file",
		)
	}
	if match("--start") {
		printStr(
			"{{|UsageCommand|}}--start{{[-]}} {{|UsageApp|}}<container>{{[-]}} [{{|UsageApp|}}<container>{{[-]}} ...]{{[-]}}",
			"	Start container(s) by name (raw '{{|UsageCommand|}}docker start{{[-]}}', not compose-scoped)",
		)
	}
	if match("--stop") {
		printStr(
			"{{|UsageCommand|}}--stop{{[-]}} {{|UsageApp|}}<container>{{[-]}} [{{|UsageApp|}}<container>{{[-]}} ...]{{[-]}}",
			"	Stop container(s) by name (raw '{{|UsageCommand|}}docker stop{{[-]}}', not compose-scoped)",
		)
	}
	if match("--restart") {
		printStr(
			"{{|UsageCommand|}}--restart{{[-]}} {{|UsageApp|}}<container>{{[-]}} [{{|UsageApp|}}<container>{{[-]}} ...]{{[-]}}",
			"	Restart container(s) by name (raw '{{|UsageCommand|}}docker restart{{[-]}}', not compose-scoped)",
		)
	}
	if match("--start-all", "--stop-all", "--restart-all") {
		printStr(
			"{{|UsageCommand|}}--start-all{{[-]}}",
			"{{|UsageCommand|}}--stop-all{{[-]}}",
			"{{|UsageCommand|}}--restart-all{{[-]}}",
			"	Start/stop/restart every container Docker knows about, not just "+version.ApplicationName+"-managed ones",
		)
	}
	if match("--start-stopped", "--stop-started", "--restart-started") {
		printStr(
			"{{|UsageCommand|}}--start-stopped{{[-]}}",
			"{{|UsageCommand|}}--stop-started{{[-]}}",
			"{{|UsageCommand|}}--restart-started{{[-]}}",
			"	Same as the -all variants, but only targets currently-stopped/-running containers",
		)
	}
	if match("--logs") {
		printStr(
			"{{|UsageCommand|}}--logs{{[-]}} {{|UsageApp|}}<container>{{[-]}}",
			"	Show container logs by name (raw '{{|UsageCommand|}}docker logs{{[-]}}', not compose-scoped). Use {{|UsageCommand|}}-F --logs{{[-]}} to follow.",
		)
	}

	if match("--config-show", "--show-config", "--config-folder", "--config-compose-folder", "--config-panel",
		"--config-web-ancestors", "--config-web-frame-ancestors", "--config-web-hosts", "--config-web-allowed-hosts") {
		printStr(
			"{{|UsageCommand|}}--config-show{{[-]}}",
			"{{|UsageCommand|}}--show-config{{[-]}}",
			"	Shows the current configuration options",
			"{{|UsageCommand|}}--config-folder{{[-]}} {{|UsageFile|}}<path>{{[-]}}",
			"	Sets the folder where application variables are stored.",
			"{{|UsageCommand|}}--config-compose-folder{{[-]}} {{|UsageFile|}}<path>{{[-]}}",
			"	Sets the folder where the docker-compose.yml file is stored.",
			"{{|UsageCommand|}}--config-panel{{[-]}} {{|UsageOption|}}<log|console|none>{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			"	Sets which panel shows below the menus (see {{|UsageCommand|}}-T{{[-]}} for connection types).",
			"{{|UsageCommand|}}--config-web-ancestors{{[-]}} [{{|UsageVar|}}<site>{{[-]}} ...|{{|UsageOption|}}none{{[-]}}]",
			"{{|UsageCommand|}}--config-web-frame-ancestors{{[-]}} [{{|UsageVar|}}<site>{{[-]}} ...|{{|UsageOption|}}none{{[-]}}]",
			"	Sets the sites allowed to embed the web server in a frame (CSP frame-ancestors), such as a dashboard at {{|UsageVar|}}https://organizr.example.com{{[-]}}. {{|UsageOption|}}none{{[-]}} clears them; no argument shows them. Takes effect when the server restarts.",
			"{{|UsageCommand|}}--config-web-hosts{{[-]}} [{{|UsageVar|}}<host>{{[-]}} ...|{{|UsageOption|}}none{{[-]}}]",
			"{{|UsageCommand|}}--config-web-allowed-hosts{{[-]}} [{{|UsageVar|}}<host>{{[-]}} ...|{{|UsageOption|}}none{{[-]}}]",
			"	Sets the host names browsers may use to reach the web server with plain HTTP and no password, such as a reverse proxy's {{|UsageVar|}}ds2.example.com{{[-]}}. Other names are refused, except IP addresses, {{|UsageVar|}}localhost{{[-]}}, names under {{|UsageVar|}}.localhost{{[-]}} and this machine's hostname. {{|UsageVar|}}*{{[-]}} (the default) allows any name; {{|UsageOption|}}none{{[-]}} allows only those; no argument shows them. Takes effect when the server restarts.",
		)
	}
	if match("--disconnect", "--server") {
		printStr(
			"{{|UsageCommand|}}--disconnect{{[-]}}",
			"	Release the active editor session edit lock (graceful, waits up to 10s).",
			"{{|UsageCommand|}}--disconnect{{[-]}} [{{|UsageOption|}}all{{[-]}}|{{|UsageOption|}}web{{[-]}}|{{|UsageOption|}}ssh{{[-]}}|{{|UsageVar|}}<port>{{[-]}}|{{|UsageVar|}}<ip:port>{{[-]}}]",
			"	Disconnect sessions matching the target. A bare port number (SSH or web) disconnects all sessions on the server instance using that port.",
		)
	}
	if match("-e", "--env") {
		printStr(
			"{{|UsageCommand|}}-e --env{{[-]}}",
			"	Update your '{{|UsageFile|}}.env{{[-]}}' files with new variables",
		)
	}
	if match("--env-appvars") {
		printStr(
			"{{|UsageCommand|}}--env-appvars{{[-]}} {{|UsageApp|}}<app>{{[-]}} [{{|UsageApp|}}<app>{{[-]}} ...]{{[-]}}",
			"	List all variable names for the app(s) specified",
		)
	}
	if match("--env-appvars-lines") {
		printStr(
			"{{|UsageCommand|}}--env-appvars-lines{{[-]}} {{|UsageApp|}}<app>{{[-]}} [{{|UsageApp|}}<app>{{[-]}} ...]{{[-]}}",
			"	List all variables and values for the app(s) specified",
		)
	}
	if match("--env-get", "--env-get=") {
		printStr(
			"{{|UsageCommand|}}--env-get{{[-]}} {{|UsageVar|}}<var>{{[-]}} [{{|UsageVar|}}<var>{{[-]}} ...]{{[-]}}",
			"{{|UsageCommand|}}--env-get={{[-]}}{{|UsageVar|}}<var>{{[-]}}",
			"	Get the value of a {{|UsageVar|}}<var>{{[-]}}iable (variable name is forced to UPPER CASE)",
		)
	}
	if match("--env-get-line", "--env-get-line=") {
		printStr(
			"{{|UsageCommand|}}--env-get-line{{[-]}} {{|UsageVar|}}<var>{{[-]}} [{{|UsageVar|}}<var>{{[-]}} ...]{{[-]}}",
			"{{|UsageCommand|}}--env-get-line={{[-]}}{{|UsageVar|}}<var>{{[-]}}",
			"	Get the line of a {{|UsageVar|}}<var>{{[-]}}iable (variable name is forced to UPPER CASE)",
		)
	}
	if match("--env-get-literal", "--env-get-literal=") {
		printStr(
			"{{|UsageCommand|}}--env-get-literal{{[-]}} {{|UsageVar|}}<var>{{[-]}} [{{|UsageVar|}}<var>{{[-]}} ...]{{[-]}}",
			"{{|UsageCommand|}}--env-get-literal{{[-]}}={{|UsageVar|}}<var>{{[-]}}",
			"	Get the literal value (including quotes) of a {{|UsageVar|}}<var>{{[-]}}iable (variable name is forced to UPPER CASE)",
		)
	}
	if match("--env-get-lower", "--env-get-lower=") {
		printStr(
			"{{|UsageCommand|}}--env-get-lower{{[-]}} {{|UsageVar|}}<var>{{[-]}} [{{|UsageVar|}}<var>{{[-]}} ...]{{[-]}}",
			"{{|UsageCommand|}}--env-get-lower{{[-]}}={{|UsageVar|}}<var>{{[-]}}",
			"	Get the value of a {{|UsageVar|}}<var>{{[-]}}iable",
		)
	}
	if match("--env-get-lower-line", "--env-get-lower-line=") {
		printStr(
			"{{|UsageCommand|}}--env-get-lower-line{{[-]}} {{|UsageVar|}}<var>{{[-]}} [{{|UsageVar|}}<var>{{[-]}} ...]",
			"{{|UsageCommand|}}--env-get-lower-line={{[-]}}{{|UsageVar|}}<var>{{[-]}}",
			"	Get the line of a {{|UsageVar|}}<var>{{[-]}}iable",
		)
	}
	if match("--env-get-lower-literal", "--env-get-lower-literal=") {
		printStr(
			"{{|UsageCommand|}}--env-get-lower-literal{{[-]}} {{|UsageVar|}}<var>{{[-]}} [{{|UsageVar|}}<var>{{[-]}} ...]{{[-]}}",
			"{{|UsageCommand|}}--env-get-lower-literal={{[-]}}{{|UsageVar|}}<var>{{[-]}}",
			"	Get the literal value (including quotes) of a {{|UsageVar|}}<var>{{[-]}}iable",
		)
	}
	if match("--env-set", "--env-set=") {
		printStr(
			"{{|UsageCommand|}}--env-set{{[-]}} {{|UsageVar|}}<var>=<val>{{[-]}}",
			"{{|UsageCommand|}}--env-set={{[-]}}{{|UsageVar|}}<var>,<val>{{[-]}}",
			"	Set the {{|UsageVar|}}<val>{{[-]}}ue of a {{|UsageVar|}}<var>{{[-]}}iable (variable name is forced to UPPER CASE).",
		)
	}
	if match("--env-set-lower", "--env-set-lower=") {
		printStr(
			"{{|UsageCommand|}}--env-set-lower{{[-]}} {{|UsageVar|}}<var>=<val>{{[-]}}",
			"{{|UsageCommand|}}--env-set-lower={{[-]}}{{|UsageVar|}}<var>,<val>{{[-]}}",
			"	Set the {{|UsageVar|}}<val>{{[-]}}ue of a {{|UsageVar|}}<var>{{[-]}}iable",
		)
	}
	if match("--env-edit", "--env-edit-lower") {
		printStr(
			"{{|UsageCommand|}}--env-edit{{[-]}} {{|UsageVar|}}<var>{{[-]}}",
			"{{|UsageCommand|}}--env-edit{{[-]}} {{|UsageVar|}}<app>:<var>{{[-]}}",
			"	Open the value picker TUI for a {{|UsageVar|}}<var>{{[-]}}iable (upper-cased)",
			"{{|UsageCommand|}}--env-edit-lower{{[-]}} {{|UsageVar|}}<var>{{[-]}}",
			"{{|UsageCommand|}}--env-edit-lower{{[-]}} {{|UsageVar|}}<app>:<var>{{[-]}}",
			"	Open the value picker TUI for a {{|UsageVar|}}<var>{{[-]}}iable (preserve case)",
		)
	}
	if match("-h", "--help") {
		printStr(
			"{{|UsageCommand|}}-h --help{{[-]}}",
			"	Show this usage information",
			"{{|UsageCommand|}}-h --help{{[-]}} {{|UsageOption|}}<option>{{[-]}}",
			"	Show the usage of the specified option",
		)
	}
	if match("--man") {
		printStr(
			"{{|UsageCommand|}}--man{{[-]}} {{|UsageApp|}}<app>{{[-]}}",
			"	Show documentation for the app specified",
		)
	}
	if match("--env-appfiles") {
		printStr(
			"{{|UsageCommand|}}--env-appfiles{{[-]}} {{|UsageApp|}}<app>{{[-]}}",
			"	List all .env.app.* var files for the app specified",
		)
	}
	if match("-l", "--list", "--list-added", "--list-builtin", "--list-deprecated", "--list-enabled", "--list-disabled", "--list-nondeprecated", "--list-referenced") {
		printStr(
			"{{|UsageCommand|}}-l --list{{[-]}}",
			"	List all apps",
			"{{|UsageCommand|}}--list-added{{[-]}}",
			"	List added apps",
			"{{|UsageCommand|}}--list-builtin{{[-]}}",
			"	List builtin apps",
			"{{|UsageCommand|}}--list-deprecated{{[-]}}",
			"	List deprecated apps",
			"{{|UsageCommand|}}--list-enabled{{[-]}}",
			"	List enabled apps",
			"{{|UsageCommand|}}--list-disabled{{[-]}}",
			"	List disabled apps",
			"{{|UsageCommand|}}--list-nondeprecated{{[-]}}",
			"	List non-deprecated apps",
			"{{|UsageCommand|}}--list-referenced{{[-]}}",
			"	List referenced apps",
		)
	}
	if match("--app-template-extract") {
		printStr(
			"{{|UsageCommand|}}--app-template-extract{{[-]}} {{|UsageApp|}}<appname>{{[-]}} {{|UsageOption|}}user:<subfolder>{{[-]}}",
			"	Extract a bundled app template's folder into the user app templates folder (optional subfolder is purely organizational, auto-suffixed \".d\"). A user copy takes precedence over the bundled template while it exists -- useful for drafting/testing changes before a PR. Fails if the destination already exists; add {{|UsageOption|}}-f{{[-]}}/{{|UsageOption|}}--force{{[-]}} to wipe and re-extract it.",
		)
	}
	if match("--app-template-new") {
		printStr(
			"{{|UsageCommand|}}--app-template-new{{[-]}} {{|UsageApp|}}<appname>{{[-]}} {{|UsageOption|}}user:<subfolder>{{[-]}}",
			"	Scaffold a brand-new app template in the user app templates folder from the .TEMPLATE reference. The optional subfolder is purely organizational (its segments are auto-suffixed \".d\"); the app is still identified by its own folder name.",
		)
	}
	if match("-p", "--prune") {
		printStr(
			"{{|UsageCommand|}}-p --prune{{[-]}}",
			"	Remove unused docker resources",
		)
	}
	if match("-r", "--remove") {
		printStr(
			"{{|UsageCommand|}}-r --remove{{[-]}}",
			"	Prompt to remove variables for all disabled apps",
			"{{|UsageCommand|}}-r --remove{{[-]}} {{|UsageApp|}}<app>{{[-]}} [{{|UsageApp|}}<app>{{[-]}} ...]{{[-]}}",
			"	Prompt to remove the variables for the app specified",
		)
	}
	if match("-R", "--reset") {
		printStr(
			"{{|UsageCommand|}}-R --reset{{[-]}}",
			fmt.Sprintf("	Resets {{|ApplicationName|}}%s{{[-]}} to always process environment files. This is usually not needed unless you have modified application templates yourself.", appName),
		)
	}

	if match("--uninstall") {
		printStr(
			"{{|UsageCommand|}}--uninstall{{[-]}}",
			fmt.Sprintf("	Uninstall {{|ApplicationName|}}%s{{[-]}}", appName),
		)
	}
	if match("--server", "--disconnect") {
		printStr(
			"{{|UsageCommand|}}--server{{[-]}}",
			"	Show the server status (default when no subcommand is given).",
			"{{|UsageCommand|}}--server{{[-]}} {{|UsageOption|}}start{{[-]}} [{{|UsageVar|}}<sshPort>{{[-]}} [{{|UsageVar|}}<webPort>{{[-]}}]]",
			"	Start the server daemon in the background. Port args override the config file.",
			"{{|UsageCommand|}}--server{{[-]}} {{|UsageOption|}}stop{{[-]}} [{{|UsageVar|}}<port>{{[-]}}]",
			"	Stop the running server daemon. Specify a port (SSH or web) to stop a specific instance.",
			"{{|UsageCommand|}}--server{{[-]}} {{|UsageOption|}}restart{{[-]}} [{{|UsageVar|}}<port>{{[-]}} [{{|UsageVar|}}<newSshPort>{{[-]}} [{{|UsageVar|}}<newWebPort>{{[-]}}]]]",
			"	Stop and restart the server daemon. Optionally target a specific instance by port (SSH or web) and override ports for the new instance. Use 0 or \"\" to target the single running instance when changing ports without specifying a target port.",
			"{{|UsageCommand|}}--server{{[-]}} {{|UsageOption|}}disconnect{{[-]}} [{{|UsageOption|}}all{{[-]}}|{{|UsageOption|}}web{{[-]}}|{{|UsageOption|}}ssh{{[-]}}|{{|UsageVar|}}<port>{{[-]}}|{{|UsageVar|}}<ip:port>{{[-]}}]",
			"	Alias for --disconnect. See --disconnect for full details.",
			"{{|UsageCommand|}}--server{{[-]}} {{|UsageOption|}}install{{[-]}} [{{|UsageVar|}}<sshPort>{{[-]}} [{{|UsageVar|}}<webPort>{{[-]}}]]",
			"	Install the OS service unit for the server daemon. Port args are written into the service unit and override the config file.",
			"{{|UsageCommand|}}--server{{[-]}} {{|UsageOption|}}uninstall{{[-]}}",
			"	Remove the OS service unit for the server daemon.",
			"{{|UsageCommand|}}--server{{[-]}} {{|UsageOption|}}enable{{[-]}} [{{|UsageVar|}}<sshPort>{{[-]}} [{{|UsageVar|}}<webPort>{{[-]}}]]",
			"	Install (if needed) and enable the server to start at boot.",
			"{{|UsageCommand|}}--server{{[-]}} {{|UsageOption|}}disable{{[-]}}",
			"	Disable the server from starting at boot (keeps it installed).",
			"{{|UsageCommand|}}--server-daemon{{[-]}} [{{|UsageVar|}}<sshPort>{{[-]}} [{{|UsageVar|}}<webPort>{{[-]}}]]",
			"	Run the server daemon directly in the foreground (blocking). Useful if you want to manage the process yourself rather than using '{{|UsageOption|}}--server start{{[-]}}'.",
		)
	}
	if match("-s", "--status") {
		printStr(
			"{{|UsageCommand|}}-s --status{{[-]}} {{|UsageApp|}}<app>{{[-]}} [{{|UsageApp|}}<app>{{[-]}} ...]{{[-]}}",
			"	Returns the enabled/disabled status for the app specified",
		)
	}
	if match("--status-disable", "--status-enable") {
		printStr(
			"{{|UsageCommand|}}--status-disable{{[-]}} {{|UsageApp|}}<app>{{[-]}} [{{|UsageApp|}}<app>{{[-]}} ...]{{[-]}}",
			"	Disable the app specified",
			"{{|UsageCommand|}}--status-enable{{[-]}} {{|UsageApp|}}<app>{{[-]}} [{{|UsageApp|}}<app>{{[-]}} ...]{{[-]}}",
			"	Enable the app specified",
		)
	}
	if match("-t", "--test") {
		printStr(
			"{{|UsageCommand|}}-t --test{{[-]}} {{|UsageFile|}}<test_name>{{[-]}}",
			"	Run tests to check the program",
		)
	}
	if match("-T", "--theme", "--theme-list", "--theme-table",
		"--theme-lines", "--theme-no-lines",
		"--theme-borders", "--theme-no-borders", "--theme-border", "--theme-no-border",
		"--theme-large-buttons", "--theme-no-large-buttons",
		"--theme-shadows", "--theme-no-shadows", "--theme-shadow", "--theme-no-shadow", "--theme-shadow-level",
		"--theme-scrollbar", "--theme-no-scrollbar", "--theme-scrollbars", "--theme-no-scrollbars",
		"--theme-spinner", "--theme-no-spinner", "--theme-spinners", "--theme-no-spinners", "--theme-spinner-speed",
		"--theme-refresh-rate",
		"--theme-border-color",
		"--theme-dialog-title", "--theme-submenu-title", "--theme-panel-title",
		"--theme-checkbox-brackets", "--theme-radio-brackets",
		"--theme-menu-brackets", "--theme-no-menu-brackets",
		"--theme-tab-layout", "--theme-markdown-hyperlinks", "--theme-hyperlinks", "--theme-show-preview", "--theme-no-show-preview",
		"--theme-pane-layout",
		"--theme-extract", "--theme-extract-all") {
		printStr(
			"{{|UsageCommand|}}-T --theme{{[-]}} [{{|UsageTheme|}}<themename>{{[-]}} | {{|UsageTheme|}}user:<themename>{{[-]}} | {{|UsageTheme|}}<path>.ds2theme{{[-]}} | {{|UsageTheme|}}file:<path>{{[-]}}] [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			"	Apply a theme. No arg shows the current theme.",
			"	  {{|UsageTheme|}}<themename>{{[-]}}: embedded theme   {{|UsageTheme|}}user:<themename>{{[-]}}: user themes folder",
			"	  {{|UsageTheme|}}<path>.ds2theme{{[-]}} or {{|UsageTheme|}}file:<path>{{[-]}}: arbitrary file path",
			"	This and the commands below marked with a connection-type list set that setting separately for {{|UsageOption|}}local{{[-]}}, {{|UsageOption|}}ssh{{[-]}}, and {{|UsageOption|}}web{{[-]}} sessions; omitting it targets all three. A value-taking command given only a type list shows the current value for those types.",
			"	  {{|UsageOption|}}local{{[-]}}: DS2 run in a terminal on this machine (including one reached through a normal SSH login)",
			"	  {{|UsageOption|}}ssh{{[-]}}: DS2's own SSH server   {{|UsageOption|}}web{{[-]}}: DS2's own web server",
			"{{|UsageCommand|}}--theme-list{{[-]}}",
			"	Lists the available themes",
			"{{|UsageCommand|}}--theme-table{{[-]}}",
			"	Lists the available themes in a table format",
			"{{|UsageCommand|}}--theme-lines{{[-]}} | {{|UsageCommand|}}--theme-no-lines{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			"	Turn line drawing characters on or off in the GUI",
			"{{|UsageCommand|}}--theme-borders{{[-]}} | {{|UsageCommand|}}--theme-no-borders{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			"	Turn borders on or off in the GUI",
			"{{|UsageCommand|}}--theme-large-buttons{{[-]}} | {{|UsageCommand|}}--theme-no-large-buttons{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			"	Turn large (bordered) button style on or off in the GUI",
			"{{|UsageCommand|}}--theme-shadows{{[-]}} | {{|UsageCommand|}}--theme-no-shadows{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			"	Turn shadows on or off in the GUI",
			"{{|UsageCommand|}}--theme-shadow-level{{[-]}} {{|UsageOption|}}<level>{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			"	Set the shadow level (0-4 or off/light/medium/dark/solid)",
			"{{|UsageCommand|}}--theme-scrollbars{{[-]}} | {{|UsageCommand|}}--theme-no-scrollbars{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			"	Turn the scrollbar on or off in the GUI",
			"{{|UsageCommand|}}--theme-spinners{{[-]}} | {{|UsageCommand|}}--theme-no-spinners{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			"	Turn the CLI spinner on or off",
			"{{|UsageCommand|}}--theme-spinner-speed{{[-]}} {{|UsageOption|}}<ms>{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			fmt.Sprintf("	Set spinner frame speed in milliseconds (50-5000, default %d)", config.DefaultConfig().Appearance.Local.SpinnerSpeed),
			"{{|UsageCommand|}}--theme-refresh-rate{{[-]}} {{|UsageOption|}}<ms>{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			fmt.Sprintf("	Set screen repaint interval in milliseconds (16-1000, default %d)", config.DefaultConfig().Appearance.Local.RefreshRate),
			"{{|UsageCommand|}}--theme-border-color{{[-]}} {{|UsageOption|}}<level>{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			"	Set the border color (1=Border, 2=Border2, 3=Both)",
			"{{|UsageCommand|}}--theme-dialog-title{{[-]}} {{|UsageOption|}}<align>{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			"	Set dialog title alignment ({{|UsageOption|}}left{{[-]}} or {{|UsageOption|}}center{{[-]}})",
			"{{|UsageCommand|}}--theme-submenu-title{{[-]}} {{|UsageOption|}}<align>{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			"	Set submenu title alignment ({{|UsageOption|}}left{{[-]}} or {{|UsageOption|}}center{{[-]}})",
			"{{|UsageCommand|}}--theme-panel-title{{[-]}} {{|UsageOption|}}<align>{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			"	Set log panel title alignment ({{|UsageOption|}}left{{[-]}} or {{|UsageOption|}}center{{[-]}})",
			"{{|UsageCommand|}}--theme-checkbox-brackets{{[-]}} {{|UsageOption|}}<mode>{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			"	Set checkbox bracket visibility ({{|UsageOption|}}never{{[-]}}, {{|UsageOption|}}selected{{[-]}}, or {{|UsageOption|}}always{{[-]}})",
			"{{|UsageCommand|}}--theme-radio-brackets{{[-]}} {{|UsageOption|}}<mode>{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			"	Set radio button bracket visibility ({{|UsageOption|}}never{{[-]}}, {{|UsageOption|}}selected{{[-]}}, or {{|UsageOption|}}always{{[-]}})",
			"{{|UsageCommand|}}--theme-menu-brackets{{[-]}} | {{|UsageCommand|}}--theme-no-menu-brackets{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			"	Turn brackets around the focused menu item's tag on or off",
			"{{|UsageCommand|}}--theme-tab-layout{{[-]}} {{|UsageOption|}}<layout>{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			"	Set the vars editor's tab layout when 2 tabs are open ({{|UsageOption|}}maximized{{[-]}}, {{|UsageOption|}}sidebyside{{[-]}}, or {{|UsageOption|}}stacked{{[-]}})",
			"{{|UsageCommand|}}--theme-markdown-hyperlinks{{[-]}} {{|UsageOption|}}<mode>{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			"	Set markdown hyperlink rendering ({{|UsageOption|}}off{{[-]}}, {{|UsageOption|}}inline{{[-]}}, or {{|UsageOption|}}auto{{[-]}})",
			"{{|UsageCommand|}}--theme-hyperlinks{{[-]}} {{|UsageOption|}}<mode>{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			"	Set DS2's own console/path hyperlink rendering ({{|UsageOption|}}off{{[-]}}, {{|UsageOption|}}inline{{[-]}}, or {{|UsageOption|}}auto{{[-]}})",
			"{{|UsageCommand|}}--theme-show-preview{{[-]}} | {{|UsageCommand|}}--theme-no-show-preview{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			"	Show or hide the Appearance Settings preview panel by default",
			"{{|UsageCommand|}}--theme-pane-layout{{[-]}} {{|UsageOption|}}<layout>{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			"	Set the layout of Appearance Settings' Theme/Tint/Overrides panes ({{|UsageOption|}}maximized{{[-]}}, {{|UsageOption|}}sidebyside{{[-]}}, or {{|UsageOption|}}stacked{{[-]}})",
			"{{|UsageCommand|}}--theme-extract{{[-]}} {{|UsageTheme|}}<themename>{{[-]}} {{|UsageOption|}}<destdir>{{[-]}} {{|UsageOption|}}<filename>{{[-]}}",
			"	Extract a theme to a file (use {{|UsageTheme|}}user:<name>{{[-]}} for user themes; {{|UsageOption|}}user:{{[-]}} as destdir for the user themes folder)",
			"{{|UsageCommand|}}--theme-extract-all{{[-]}} {{|UsageOption|}}<destdir>{{[-]}}",
			"	Extract all embedded themes to a directory (use {{|UsageOption|}}user:{{[-]}} for the user themes folder)",
		)
	}
	if match("--tint", "--tint-list", "--tint-table") {
		printStr(
			"{{|UsageCommand|}}--tint{{[-]}}",
			"	Show the current ANSI palette tint status for local/ssh/web",
			"{{|UsageCommand|}}--tint{{[-]}} {{|UsageOption|}}<ref>{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}] [{{|UsageOption|}}<menu|programbox|cli|a,b,c>{{[-]}}]",
			"	Set an ANSI palette tint. Connection type and element may be given in either order; either or both may be omitted, meaning all. A trailing \":\" (e.g. \"programbox:\") is accepted but not required. <ref> is one of:",
			"	{{|UsageOption|}}<scheme-name>{{[-]}} -- searches {{|UsageOption|}}user:{{[-]}}, then {{|UsageOption|}}embedded:{{[-]}}, then {{|UsageOption|}}repo:{{[-]}} (below) for a matching name, using whichever is found first",
			"	{{|UsageOption|}}user:<name>{{[-]}} -- a scheme file in the user tint folder",
			"	{{|UsageOption|}}embedded:<name>{{[-]}} -- one of DS2's own bundled base16 schemes",
			fmt.Sprintf("	{{|UsageOption|}}repo:<scheme-name>{{[-]}} -- downloads a %s scheme (see --tint-list/--tint-table). Prefix <scheme-name> with {{|UsageOption|}}base16-{{[-]}}/{{|UsageOption|}}base24-{{[-]}} (tinty's own scheme-ID form, e.g. base16-mocha) to force which of the two", tintedThemingLink()),
			"	{{|UsageOption|}}file:<path>{{[-]}} -- a local base16 scheme YAML file",
			"	{{|UsageOption|}}\"\"{{[-]}} or {{|UsageOption|}}none:{{[-]}} -- clears the tint",
			"	{{|UsageOption|}}menu{{[-]}} is DS2's own menus/dialogs/panels; {{|UsageOption|}}programbox{{[-]}} is a streamed command dialog's output; {{|UsageOption|}}cli{{[-]}} is a bare, non-interactive invocation, only ever meaningful for {{|UsageOption|}}local{{[-]}}. {{|UsageOption|}}cli{{[-]}} is silently skipped for ssh/web when the connection type is omitted or {{|UsageOption|}}all{{[-]}}, but an error if a connection type other than {{|UsageOption|}}local{{[-]}} is named explicitly alongside it.",
			"{{|UsageCommand|}}--tint-list{{[-]}} [{{|UsageOption|}}<repo:|user:|embedded:|all:>{{[-]}} ...] [{{|UsageOption|}}<search-word>{{[-]}} ...]",
			"	List scheme names as {{|UsageOption|}}base16-{{[-]}}/{{|UsageOption|}}base24-{{[-]}}<scheme-name>, from the given source(s) (default: all; args may repeat, mix commas and spaces, and come in any order). More than one source prefixes each name \"<source>:\" to stay unambiguous. Every search word given must match a whole word (case-insensitive) in the slug; a bare {{|UsageOption|}}base16{{[-]}}/{{|UsageOption|}}base24{{[-]}} word narrows by system instead (e.g. {{|UsageCommand|}}--tint-list{{[-]}} {{|UsageOption|}}repo:{{[-]}} {{|UsageOption|}}ayu{{[-]}} {{|UsageOption|}}base24{{[-]}}).",
			"{{|UsageCommand|}}--tint-table{{[-]}} [{{|UsageOption|}}<repo:|user:|embedded:|all:>{{[-]}} ...] [{{|UsageOption|}}<search-word>{{[-]}} ...]",
			"	Show a table of schemes: slug, description, base16/base24 availability, from the given source(s) (default: all; args may repeat, mix commas and spaces, and come in any order). Every search word given must match a whole word somewhere in the scheme's metadata (slug, name, variant, or author -- e.g. {{|UsageCommand|}}--tint-table{{[-]}} {{|UsageOption|}}ayu dark{{[-]}} or {{|UsageOption|}}Kempson,light{{[-]}}). More than one source adds a Source column.",
		)
	}
	if match("--theme-tint", "--theme-no-tint") {
		printStr(
			"{{|UsageCommand|}}--theme-tint{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}] [{{|UsageOption|}}<menu|programbox|cli|a,b,c>{{[-]}}]",
			"	Enable an already-configured ANSI palette tint. Either arg may be omitted (meaning all) or given in either order. A trailing \":\" on an element (e.g. \"programbox:\") is accepted but not required.",
			"{{|UsageCommand|}}--theme-no-tint{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}] [{{|UsageOption|}}<menu|programbox|cli|a,b,c>{{[-]}}]",
			"	Disable an already-configured ANSI palette tint without discarding it. Same optional, either-order args as --theme-tint.",
		)
	}
	if match("--ansi-override") {
		printStr(
			"{{|UsageCommand|}}--ansi-override{{[-]}} {{|UsageOption|}}<slot>{{[-]}} {{|UsageOption|}}<value>{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			"	Override one of the 16 standard ANSI colors directly, independent of any tint. <value> \"none\" clears it. No connection type means all.",
			"	  <slot>: black, red, green, yellow, blue, magenta, cyan, white, or bright-<one of those>; or the equivalent base16/base24 slot name (base08 for red, etc.)",
		)
	}
	if match("--theme-ansi-override", "--theme-no-ansi-override") {
		printStr(
			"{{|UsageCommand|}}--theme-ansi-override{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}] [{{|UsageOption|}}<menu|programbox|cli|a,b,c>{{[-]}}]",
			"	Enable already-configured ANSI color overrides. Either arg may be omitted (meaning all) or given in either order. A trailing \":\" on an element (e.g. \"programbox:\") is accepted but not required.",
			"{{|UsageCommand|}}--theme-no-ansi-override{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}] [{{|UsageOption|}}<menu|programbox|cli|a,b,c>{{[-]}}]",
			"	Disable ANSI color overrides without discarding them. Same optional, either-order args as --theme-ansi-override.",
		)
	}
	if match("--theme-spinner-speed") {
		printStr(
			"{{|UsageCommand|}}--theme-spinner-speed{{[-]}} {{|UsageOption|}}<ms>{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			fmt.Sprintf("	Set spinner frame speed in milliseconds (50-5000, default %d)", config.DefaultConfig().Appearance.Local.SpinnerSpeed),
		)
	}
	if match("--theme-refresh-rate") {
		printStr(
			"{{|UsageCommand|}}--theme-refresh-rate{{[-]}} {{|UsageOption|}}<ms>{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			fmt.Sprintf("	Set screen repaint interval in milliseconds (16-1000, default %d)", config.DefaultConfig().Appearance.Local.RefreshRate),
		)
	}
	if match("-u", "--update", "--update-app", "--update-templates") {
		printStr(
			"{{|UsageCommand|}}-u --update{{[-]}} [{{|UsageBranch|}}<AppVersionOrChannel>{{[-]}} [{{|UsageBranch|}}<TemplateBranch>{{[-]}}]]",
			fmt.Sprintf("	Update {{|ApplicationName|}}%s{{[-]}} and {{|ApplicationName|}}DockSTARTer-Templates{{[-]}}. Optionally specify version/channel and template branch.", appName),
			"{{|UsageCommand|}}--update-app{{[-]}} [{{|UsageBranch|}}<AppVersionOrChannel>{{[-]}}]",
			fmt.Sprintf("	Update {{|ApplicationName|}}%s{{[-]}} only. Optionally specify a version like 'v2.0.0.1' or a channel like 'testing'.", appName),
			"{{|UsageCommand|}}--update-templates{{[-]}} [{{|UsageBranch|}}<TemplateBranch>{{[-]}}]",
			"	Update {{|ApplicationName|}}DockSTARTer-Templates{{[-]}} only. Optionally specify a branch.",
			"",
			"	Any of the above accept {{|UsageBranch|}}<owner>[/<repo>]@<ref>{{[-]}} in place of a bare version/branch to update from a fork instead of the official repo, e.g. '{{|UsageBranch|}}someuser@my-branch{{[-]}}' or '{{|UsageBranch|}}someuser/DockSTARTer-Templates@my-branch{{[-]}}'. A trailing '{{|UsageBranch|}}@{{[-]}}' with nothing after it (e.g. '{{|UsageBranch|}}someuser@{{[-]}}') switches repos while keeping the normal default branch/channel. A leading '{{|UsageBranch|}}@{{[-]}}' with nothing before it (e.g. '{{|UsageBranch|}}@main{{[-]}}', or just '{{|UsageBranch|}}@{{[-]}}' alone) explicitly means the official repo.",
			"",
			"	Omitting the argument entirely repeats whichever repo is currently in play -- for {{|UsageCommand|}}--update-templates{{[-]}}, whatever a prior explicit call last switched to; for {{|UsageCommand|}}--update-app{{[-]}}/{{|UsageCommand|}}-u{{[-]}}'s app version, whichever repo the running binary was actually built from. The leading-'@' form above forces back to the official repo either way without having to remember/retype a branch name.",
		)
	}
	if match("--setcap", "--config-setcap", "--config-no-setcap") {
		printStr(
			"{{|UsageCommand|}}--setcap{{[-]}}",
			fmt.Sprintf("	Offer to grant the {{|UsageVar|}}CAP_CHOWN{{[-]}}/{{|UsageVar|}}CAP_FOWNER{{[-]}} Linux file capabilities to the {{|ApplicationName|}}%s{{[-]}} binary (via '{{|UsageCommand|}}sudo setcap{{[-]}}'), so permission fixes never need '{{|UsageCommand|}}sudo{{[-]}}'. Combine with {{|UsageOption|}}-y{{[-]}} for scripted setup. Re-applied automatically after updates.", appName),
			"{{|UsageCommand|}}--config-setcap{{[-]}}",
			"	Enable and apply the capability grant directly, without asking.",
			"{{|UsageCommand|}}--config-no-setcap{{[-]}}",
			"	Disable the capability grant and remove it from the binary.",
		)
	}
	if match("-V", "--version") {
		printStr(
			"{{|UsageCommand|}}-V --version{{[-]}} [{{|UsageBranch|}}<AppBranch>{{[-]}} [{{|UsageBranch|}}<TemplateBranch>{{[-]}}]]",
			"	Display version information. Optionally specify branches to check remote versions.",
		)
	}
	if match("--sysinfo") {
		printStr(
			"{{|UsageCommand|}}--sysinfo{{[-]}}",
			"	Display diagnostic system info (versions, paths, user info) -- the same info shown in a fatal-crash report. Handy for troubleshooting issues that don't produce an actual crash.",
		)
	}
	if match("--print-version") {
		printStr(
			"{{|UsageCommand|}}--print-version{{[-]}}",
			fmt.Sprintf("	Print the raw {{|ApplicationName|}}%s{{[-]}} version string and exit. Suitable for scripting.", appName),
		)
	}
	if match("--print-templates-version") {
		printStr(
			"{{|UsageCommand|}}--print-templates-version{{[-]}}",
			"	Print the raw {{|ApplicationName|}}DockSTARTer-Templates{{[-]}} version string and exit. Suitable for scripting.",
		)
	}

	if showAll && !noHeading {
		printStr(
			"",
			"Menu Commands:",
			"",
		)
	}

	// Menu Commands
	if match("--edit-global", "--start-edit-global") {
		printStr(
			"{{|UsageCommand|}}--edit-global{{[-]}}",
			"	Open the global environment variables editor (root session).",
			"{{|UsageCommand|}}--start-edit-global{{[-]}}",
			"	Open the global environment variables editor (restore nav stack).",
		)
	}
	if match("--edit-app", "--start-edit-app") {
		printStr(
			"{{|UsageCommand|}}--edit-app{{[-]}} {{|UsageApp|}}<app>{{[-]}}",
			"	Open the environment variables editor for the specified app (root session).",
			"{{|UsageCommand|}}--start-edit-app{{[-]}} {{|UsageApp|}}<app>{{[-]}}",
			"	Open the environment variables editor for the specified app (restore nav stack).",
		)
	}
	if match("-M", "--menu") {
		printStr(
			"{{|UsageCommand|}}-M --menu{{[-]}}",
			fmt.Sprintf("	Start the menu system. This is the same as typing '{{|UsageCommand|}}%s{{[-]}}'.", appCmd),
			"{{|UsageCommand|}}-M --menu{{[-]}} < {{|UsageOption|}}page{{[-]}} >{{[-]}}",
			"	Load the page as the root (no Back button, Exit goes to shell).",
			"{{|UsageCommand|}}-M --menu{{[-]}} < {{|UsageOption|}}start-page{{[-]}} >{{[-]}}",
			"	Load the page with full navigation history (Back returns to parent).",
			"	Pages: {{|UsageOption|}}main{{[-]}} | {{|UsageOption|}}config{{[-]}} | {{|UsageOption|}}options{{[-]}}",
			"	       {{|UsageOption|}}appearance{{[-]}} (also: {{|UsageOption|}}display{{[-]}} | {{|UsageOption|}}theme{{[-]}} | {{|UsageOption|}}options-display{{[-]}} | {{|UsageOption|}}options-theme{{[-]}})",
			"	       {{|UsageOption|}}app-select{{[-]}} (also: {{|UsageOption|}}select{{[-]}} | {{|UsageOption|}}config-app-select{{[-]}})",
		)
	}
	if match("-S", "--select", "--menu-config-app-select", "--menu-app-select") {
		printStr(
			"{{|UsageCommand|}}-S --select{{[-]}}",
			"	Load the {{|UsagePage|}}Application Selection{{[-]}} page in the menu.",
		)
	}

	if target != "" && !found {
		printStr(
			fmt.Sprintf("Unknown option '{{|UsageCommand|}}%s{{[-]}}'.", target),
		)
	}

	return strings.TrimRight(sb.String(), "\n")
}
