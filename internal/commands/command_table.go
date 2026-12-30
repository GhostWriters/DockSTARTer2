package commands

import (
	"fmt"
	"strconv"
	"strings"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/version"
)

// usageSection is the part of the help an entry is listed under.
type usageSection int

const (
	usageFlags usageSection = iota // Flags: modifiers for the command after them
	usageCLI                       // CLI Commands
	usageMenu                      // Menu Commands
)

// usageHeadings names each section, as full help heads it.
var usageHeadings = map[usageSection]string{
	usageCLI:  "CLI Commands:",
	usageMenu: "Menu Commands:",
}

// command is one command: the flags that run it, aliases of each other, how it reads
// the words after it, and its Def. A command with no Title isn't in Registry: the
// modifiers, -t and the --menu-*-app-select aliases.
type command struct {
	Flags []string
	Args  argSpec
	Def
}

// usageEntry is a block of help: the commands it covers, other flags whose -h prints
// it too, and its lines, as printStr takes them. A line's ${...} tokens are filled in
// when help is printed (usageTokens).
type usageEntry struct {
	Section  usageSection
	Commands []command
	Also     []string
	Lines    []string
}

// matches reports whether -h flag prints e.
func (e usageEntry) matches(flag string) bool {
	for _, c := range e.Commands {
		for _, f := range c.Flags {
			if f == flag {
				return true
			}
		}
	}
	for _, f := range e.Also {
		if f == flag {
			return true
		}
	}
	return false
}

// usageTokens returns the replacer for the ${...} tokens in help lines, values only
// known at run time.
func usageTokens() *strings.Replacer {
	defaults := config.DefaultConfig().Appearance.Local
	return strings.NewReplacer(
		"${AppName}", version.ApplicationName,
		"${AppCmd}", version.CommandName,
		"${SpinnerSpeed}", strconv.Itoa(defaults.SpinnerSpeed),
		"${RefreshRate}", strconv.Itoa(defaults.RefreshRate),
		"${TintedThemingLink}", tintedThemingLink(),
	)
}

// buildRegistry returns every command's flags with its Def, for the commands with a
// Title. A flag in two commands is a mistake in the table.
func buildRegistry() map[string]Def {
	reg := map[string]Def{}
	for _, e := range commandTable {
		for _, c := range e.Commands {
			if c.Title == "" {
				continue
			}
			for _, f := range c.Flags {
				if _, dup := reg[f]; dup {
					panic(fmt.Sprintf("commandTable: %s is in two commands", f))
				}
				reg[f] = c.Def
			}
		}
	}
	return reg
}

// commandTable is every command, in the order help lists them.
var commandTable = []usageEntry{
	{
		Section: usageFlags,
		Commands: []command{
			{Flags: []string{"-f", "--force"}},
		},
		Lines: []string{
			"{{|UsageCommand|}}-f --force{{[-]}}",
			"	Force certain install/upgrade actions to run even if they would not be needed.",
		},
	},
	{
		Section: usageFlags,
		Commands: []command{
			{Flags: []string{"-g", "--gui"}},
		},
		Lines: []string{
			"{{|UsageCommand|}}-g --gui{{[-]}}",
			"	Use dialog boxes",
		},
	},
	{
		Section: usageFlags,
		Commands: []command{
			{Flags: []string{"-v", "--verbose"}},
		},
		Lines: []string{
			"{{|UsageCommand|}}-v --verbose{{[-]}}",
			"	Verbose. Give it again for more detail: {{|UsageCommand|}}-v{{[-]}} adds Docker image details and every dependency and health check line to compose output, {{|UsageCommand|}}-vv{{[-]}} adds image layers too. {{|UsageCommand|}}-v=N{{[-]}} or {{|UsageCommand|}}--verbose=N{{[-]}} (or {{|UsageCommand|}}:N{{[-]}}) sets the level to N, e.g. {{|UsageCommand|}}-v=2{{[-]}} is {{|UsageCommand|}}-vv{{[-]}} and {{|UsageCommand|}}-v=0{{[-]}} turns it off; a later {{|UsageCommand|}}-v{{[-]}} still adds one",
		},
	},
	{
		Section: usageFlags,
		Commands: []command{
			{Flags: []string{"-x", "--debug"}},
		},
		Lines: []string{
			"{{|UsageCommand|}}-x --debug{{[-]}}",
			"	Debug",
		},
	},
	{
		Section: usageFlags,
		Commands: []command{
			{Flags: []string{"-y", "--yes"}},
		},
		Lines: []string{
			"{{|UsageCommand|}}-y --yes{{[-]}}",
			"	Assume Yes for all prompts",
		},
	},
	{
		Section: usageFlags,
		Commands: []command{
			{Flags: []string{"-F", "--follow"}},
		},
		Lines: []string{
			"{{|UsageCommand|}}-F --follow{{[-]}}",
			"	Follow log output (used with {{|UsageCommand|}}--logs{{[-]}}) -- like other modifiers, must come before the command it modifies, e.g. {{|UsageCommand|}}-F --logs{{[-]}} {{|UsageApp|}}<container>{{[-]}}. Ctrl+C stops following and goes on to the next command.",
		},
	},
	{
		Section: usageFlags,
		Commands: []command{
			{Flags: []string{"-D", "--deps"}},
		},
		Lines: []string{
			"{{|UsageCommand|}}-D --deps{{[-]}}",
			"	Include everything the apps affect (used with {{|UsageCommand|}}-c{{[-]}}) -- for stop, kill, pause, unpause, rm, down and restart, the apps that depend on them (up and the like already include their dependencies). Must come before the command, e.g. {{|UsageCommand|}}-D -c stop{{[-]}} {{|UsageApp|}}<app>{{[-]}}",
		},
	},
	{
		Section: usageFlags,
		Commands: []command{
			{Flags: []string{"--no-deps"}},
		},
		Lines: []string{
			"{{|UsageCommand|}}--no-deps{{[-]}}",
			"	Act on the named apps only (used with {{|UsageCommand|}}-c{{[-]}}) -- no dependencies for up, update, create, start and pull, and no restart: true dependents for restart. Must come before the command, e.g. {{|UsageCommand|}}--no-deps -c up{{[-]}} {{|UsageApp|}}<app>{{[-]}}",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"-a", "--add"}, Args: argSpec{Min: 1, Max: -1, Missing: []string{"one or more application names"}, NoFilters: true}, Def: Def{NeedsEnv: true, Title: "Add Application", SessionLocked: true, ConsoleSafe: true, AppsChanging: true}},
		},
		Lines: []string{
			"{{|UsageCommand|}}-a --add{{[-]}} {{|UsageApp|}}<app>{{[-]}} [{{|UsageApp|}}<app>{{[-]}} ...]{{[-]}}",
			"	Add the default variables for the app(s) specified",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"-c", "--compose"}, Args: argSpec{Parse: parseCompose}, Def: Def{Title: "Docker Compose", SessionLocked: true, ConsoleSafe: true}},
		},
		Lines: []string{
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
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"--start"}, Args: argSpec{Min: 1, Max: -1, Missing: []string{"at least one container name"}, NoFilters: true}, Def: Def{Title: "Start Container", SessionLocked: true, ConsoleSafe: true}},
		},
		Lines: []string{
			"{{|UsageCommand|}}--start{{[-]}} {{|UsageApp|}}<container>{{[-]}} [{{|UsageApp|}}<container>{{[-]}} ...]{{[-]}}",
			"	Start container(s) by name (raw '{{|UsageCommand|}}docker start{{[-]}}', not compose-scoped)",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"--stop"}, Args: argSpec{Min: 1, Max: -1, Missing: []string{"at least one container name"}, NoFilters: true}, Def: Def{Title: "Stop Container", SessionLocked: true, ConsoleSafe: true}},
		},
		Lines: []string{
			"{{|UsageCommand|}}--stop{{[-]}} {{|UsageApp|}}<container>{{[-]}} [{{|UsageApp|}}<container>{{[-]}} ...]{{[-]}}",
			"	Stop container(s) by name (raw '{{|UsageCommand|}}docker stop{{[-]}}', not compose-scoped)",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"--restart"}, Args: argSpec{Min: 1, Max: -1, Missing: []string{"at least one container name"}, NoFilters: true}, Def: Def{Title: "Restart Container", SessionLocked: true, ConsoleSafe: true}},
		},
		Lines: []string{
			"{{|UsageCommand|}}--restart{{[-]}} {{|UsageApp|}}<container>{{[-]}} [{{|UsageApp|}}<container>{{[-]}} ...]{{[-]}}",
			"	Restart container(s) by name (raw '{{|UsageCommand|}}docker restart{{[-]}}', not compose-scoped)",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"--start-all"}, Def: Def{Title: "Start All Containers", SessionLocked: true, ConsoleSafe: true}},
			{Flags: []string{"--stop-all"}, Def: Def{Title: "Stop All Containers", SessionLocked: true, ConsoleSafe: true}},
			{Flags: []string{"--restart-all"}, Def: Def{Title: "Restart All Containers", SessionLocked: true, ConsoleSafe: true}},
		},
		Lines: []string{
			"{{|UsageCommand|}}--start-all{{[-]}}",
			"{{|UsageCommand|}}--stop-all{{[-]}}",
			"{{|UsageCommand|}}--restart-all{{[-]}}",
			"	Start/stop/restart every container Docker knows about, not just ${AppName}-managed ones",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"--start-stopped"}, Def: Def{Title: "Start Stopped Containers", SessionLocked: true, ConsoleSafe: true}},
			{Flags: []string{"--stop-started"}, Def: Def{Title: "Stop Started Containers", SessionLocked: true, ConsoleSafe: true}},
			{Flags: []string{"--restart-started"}, Def: Def{Title: "Restart Started Containers", SessionLocked: true, ConsoleSafe: true}},
		},
		Lines: []string{
			"{{|UsageCommand|}}--start-stopped{{[-]}}",
			"{{|UsageCommand|}}--stop-started{{[-]}}",
			"{{|UsageCommand|}}--restart-started{{[-]}}",
			"	Same as the -all variants, but only targets currently-stopped/-running containers",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"--logs"}, Args: argSpec{Min: 1, Max: 1, Missing: []string{"a container name"}, NoFilters: true}, Def: Def{Title: "Container Logs", ConsoleSafe: true}},
		},
		Lines: []string{
			"{{|UsageCommand|}}--logs{{[-]}} {{|UsageApp|}}<container>{{[-]}}",
			"	Show container logs by name (raw '{{|UsageCommand|}}docker logs{{[-]}}', not compose-scoped). Use {{|UsageCommand|}}-F --logs{{[-]}} to follow.",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"--config-show", "--show-config"}, Def: Def{Title: "Show Configuration", ConsoleSafe: true, NoComposeCheck: true}},
			{Flags: []string{"--config-folder"}, Args: argSpec{Max: 1}, Def: Def{Title: "Config Folder", SessionLocked: true, ConsoleSafe: true, ConfigChanging: true, RequiresSudo: true, NoComposeCheck: true}},
			{Flags: []string{"--config-compose-folder"}, Args: argSpec{Max: 1}, Def: Def{Title: "Compose Folder", SessionLocked: true, ConsoleSafe: true, ConfigChanging: true, RequiresSudo: true, NoComposeCheck: true}},
			{Flags: []string{"--config-panel"}, Args: argSpec{Max: 2}, Def: Def{Title: "Set Panel Mode", ConfigChanging: true, ConsoleBlocked: true, NoComposeCheck: true}},
			// Blocked from the console: a web session could otherwise let another
			// site embed the terminal.
			{Flags: []string{"--config-web-ancestors", "--config-web-frame-ancestors"}, Args: argSpec{Max: -1}, Def: Def{Title: "Set Web Frame Ancestors", ConfigChanging: true, ConsoleBlocked: true, NoComposeCheck: true}},
			// Blocked from the console: a web session could otherwise open the web
			// server to other host names.
			{Flags: []string{"--config-web-hosts", "--config-web-allowed-hosts"}, Args: argSpec{Max: -1}, Def: Def{Title: "Set Web Allowed Hosts", ConfigChanging: true, ConsoleBlocked: true, NoComposeCheck: true}},
		},
		Lines: []string{
			"{{|UsageCommand|}}--config-show{{[-]}}",
			"{{|UsageCommand|}}--show-config{{[-]}}",
			"	Shows the current configuration options",
			"{{|UsageCommand|}}--config-folder{{[-]}} [{{|UsageFile|}}<path>{{[-]}}]",
			"	Sets the folder that the apps' settings folder, 'appdata', is in by default. Nothing is moved there; no argument shows it.",
			"{{|UsageCommand|}}--config-compose-folder{{[-]}} [{{|UsageFile|}}<path>{{[-]}}]",
			"	Sets the folder with the '.env' and 'docker-compose.yml' files. Nothing is moved there; no argument shows it.",
			"{{|UsageCommand|}}--config-panel{{[-]}} {{|UsageOption|}}<log|console|none>{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			"	Sets which panel shows below the menus (see {{|UsageCommand|}}-T{{[-]}} for connection types).",
			"{{|UsageCommand|}}--config-web-ancestors{{[-]}} [{{|UsageVar|}}<site>{{[-]}} ...|{{|UsageOption|}}none{{[-]}}]",
			"{{|UsageCommand|}}--config-web-frame-ancestors{{[-]}} [{{|UsageVar|}}<site>{{[-]}} ...|{{|UsageOption|}}none{{[-]}}]",
			"	Sets the sites allowed to embed the web server in a frame (CSP frame-ancestors), such as a dashboard at {{|UsageVar|}}https://organizr.example.com{{[-]}}. {{|UsageOption|}}none{{[-]}} clears them; no argument shows them. Takes effect when the server restarts.",
			"{{|UsageCommand|}}--config-web-hosts{{[-]}} [{{|UsageVar|}}<host>{{[-]}} ...|{{|UsageOption|}}none{{[-]}}]",
			"{{|UsageCommand|}}--config-web-allowed-hosts{{[-]}} [{{|UsageVar|}}<host>{{[-]}} ...|{{|UsageOption|}}none{{[-]}}]",
			"	Sets the host names browsers may use to reach the web server with plain HTTP and no password, such as a reverse proxy's {{|UsageVar|}}ds2.example.com{{[-]}}. Other names are refused, except IP addresses, {{|UsageVar|}}localhost{{[-]}}, names under {{|UsageVar|}}.localhost{{[-]}} and this machine's hostname. {{|UsageVar|}}*{{[-]}} (the default) allows any name; {{|UsageOption|}}none{{[-]}} allows only those; no argument shows them. Takes effect when the server restarts.",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"--disconnect"}, Args: argSpec{Max: 1}, Def: Def{Title: "Disconnect Session", ConsoleBlocked: true}},
		},
		Also: []string{"--server"},
		Lines: []string{
			"{{|UsageCommand|}}--disconnect{{[-]}}",
			"	Close the session that is editing the configuration, waiting up to 10 seconds for it. With {{|UsageCommand|}}-f{{[-]}}, the program it runs in is stopped if it doesn't close; for a server, that ends every session.",
			"{{|UsageCommand|}}--disconnect{{[-]}} {{|UsageOption|}}all{{[-]}}|{{|UsageOption|}}web{{[-]}}|{{|UsageOption|}}ssh{{[-]}}|{{|UsageVar|}}<port>{{[-]}}|{{|UsageVar|}}<ip>{{[-]}}",
			"	Disconnect server sessions: all of them, those of the web or the SSH server, those of the server using a port, or those from an IP address.",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"-e", "--env"}, Def: Def{Title: "Creating Environment Variables", SessionLocked: true, ConsoleSafe: true}},
		},
		Lines: []string{
			"{{|UsageCommand|}}-e --env{{[-]}}",
			"	Update your '{{|UsageFile|}}.env{{[-]}}' files with new variables",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"--env-appvars"}, Args: argSpec{Min: 1, Max: -1, Missing: []string{"one or more application names"}, NoFilters: true}, Def: Def{NeedsEnv: true, Title: "Variables for Application", ConsoleSafe: true}},
		},
		Lines: []string{
			"{{|UsageCommand|}}--env-appvars{{[-]}} {{|UsageApp|}}<app>{{[-]}} [{{|UsageApp|}}<app>{{[-]}} ...]{{[-]}}",
			"	List all variable names for the app(s) specified",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"--env-appvars-lines"}, Args: argSpec{Min: 1, Max: -1, Missing: []string{"one or more application names"}, NoFilters: true}, Def: Def{NeedsEnv: true, Title: "Variable Lines for Application", ConsoleSafe: true}},
		},
		Lines: []string{
			"{{|UsageCommand|}}--env-appvars-lines{{[-]}} {{|UsageApp|}}<app>{{[-]}} [{{|UsageApp|}}<app>{{[-]}} ...]{{[-]}}",
			"	List all variables and values for the app(s) specified",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"--env-get"}, Args: argSpec{Min: 1, Max: -1, Missing: []string{"one or more variable names"}, Equals: true}, Def: Def{NeedsEnv: true, Title: "Get Value of Variable", ConsoleSafe: true}},
		},
		Also: []string{"--env-get="},
		Lines: []string{
			"{{|UsageCommand|}}--env-get{{[-]}} {{|UsageVar|}}<var>{{[-]}} [{{|UsageVar|}}<var>{{[-]}} ...]{{[-]}}",
			"{{|UsageCommand|}}--env-get={{[-]}}{{|UsageVar|}}<var>{{[-]}}",
			"	Get the value of a {{|UsageVar|}}<var>{{[-]}}iable (variable name is forced to UPPER CASE)",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"--env-get-line"}, Args: argSpec{Min: 1, Max: -1, Missing: []string{"one or more variable names"}, Equals: true}, Def: Def{NeedsEnv: true, Title: "Get Line of Variable", ConsoleSafe: true}},
		},
		Also: []string{"--env-get-line="},
		Lines: []string{
			"{{|UsageCommand|}}--env-get-line{{[-]}} {{|UsageVar|}}<var>{{[-]}} [{{|UsageVar|}}<var>{{[-]}} ...]{{[-]}}",
			"{{|UsageCommand|}}--env-get-line={{[-]}}{{|UsageVar|}}<var>{{[-]}}",
			"	Get the line of a {{|UsageVar|}}<var>{{[-]}}iable (variable name is forced to UPPER CASE)",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"--env-get-literal"}, Args: argSpec{Min: 1, Max: -1, Missing: []string{"one or more variable names"}, Equals: true}, Def: Def{NeedsEnv: true, Title: "Get Literal Value of Variable", ConsoleSafe: true}},
		},
		Also: []string{"--env-get-literal="},
		Lines: []string{
			"{{|UsageCommand|}}--env-get-literal{{[-]}} {{|UsageVar|}}<var>{{[-]}} [{{|UsageVar|}}<var>{{[-]}} ...]{{[-]}}",
			"{{|UsageCommand|}}--env-get-literal{{[-]}}={{|UsageVar|}}<var>{{[-]}}",
			"	Get the literal value (including quotes) of a {{|UsageVar|}}<var>{{[-]}}iable (variable name is forced to UPPER CASE)",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"--env-get-lower"}, Args: argSpec{Min: 1, Max: -1, Missing: []string{"one or more variable names"}, Equals: true}, Def: Def{NeedsEnv: true, Title: "Get Value of Variable", ConsoleSafe: true}},
		},
		Also: []string{"--env-get-lower="},
		Lines: []string{
			"{{|UsageCommand|}}--env-get-lower{{[-]}} {{|UsageVar|}}<var>{{[-]}} [{{|UsageVar|}}<var>{{[-]}} ...]{{[-]}}",
			"{{|UsageCommand|}}--env-get-lower{{[-]}}={{|UsageVar|}}<var>{{[-]}}",
			"	Get the value of a {{|UsageVar|}}<var>{{[-]}}iable",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"--env-get-lower-line"}, Args: argSpec{Min: 1, Max: -1, Missing: []string{"one or more variable names"}, Equals: true}, Def: Def{NeedsEnv: true, Title: "Get Line of Variable", ConsoleSafe: true}},
		},
		Also: []string{"--env-get-lower-line="},
		Lines: []string{
			"{{|UsageCommand|}}--env-get-lower-line{{[-]}} {{|UsageVar|}}<var>{{[-]}} [{{|UsageVar|}}<var>{{[-]}} ...]",
			"{{|UsageCommand|}}--env-get-lower-line={{[-]}}{{|UsageVar|}}<var>{{[-]}}",
			"	Get the line of a {{|UsageVar|}}<var>{{[-]}}iable",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"--env-get-lower-literal"}, Args: argSpec{Min: 1, Max: -1, Missing: []string{"one or more variable names"}, Equals: true}, Def: Def{NeedsEnv: true, Title: "Get Literal Value of Variable", ConsoleSafe: true}},
		},
		Also: []string{"--env-get-lower-literal="},
		Lines: []string{
			"{{|UsageCommand|}}--env-get-lower-literal{{[-]}} {{|UsageVar|}}<var>{{[-]}} [{{|UsageVar|}}<var>{{[-]}} ...]{{[-]}}",
			"{{|UsageCommand|}}--env-get-lower-literal={{[-]}}{{|UsageVar|}}<var>{{[-]}}",
			"	Get the literal value (including quotes) of a {{|UsageVar|}}<var>{{[-]}}iable",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"--env-set"}, Args: argSpec{Min: 1, Max: -1, Missing: []string{"a variable name and a value"}, Equals: true, EqualsPair: true, Check: checkPairs}, Def: Def{NeedsEnv: true, Title: "Set Value of Variable", SessionLocked: true, ConsoleSafe: true}},
		},
		Also: []string{"--env-set="},
		Lines: []string{
			"{{|UsageCommand|}}--env-set{{[-]}} {{|UsageVar|}}<var>=<val>{{[-]}}",
			"{{|UsageCommand|}}--env-set={{[-]}}{{|UsageVar|}}<var>,<val>{{[-]}}",
			"	Set the {{|UsageVar|}}<val>{{[-]}}ue of a {{|UsageVar|}}<var>{{[-]}}iable (variable name is forced to UPPER CASE).",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"--env-set-lower"}, Args: argSpec{Min: 1, Max: -1, Missing: []string{"a variable name and a value"}, Equals: true, EqualsPair: true, Check: checkPairs}, Def: Def{NeedsEnv: true, Title: "Set Value of Variable", SessionLocked: true, ConsoleSafe: true}},
		},
		Also: []string{"--env-set-lower="},
		Lines: []string{
			"{{|UsageCommand|}}--env-set-lower{{[-]}} {{|UsageVar|}}<var>=<val>{{[-]}}",
			"{{|UsageCommand|}}--env-set-lower={{[-]}}{{|UsageVar|}}<var>,<val>{{[-]}}",
			"	Set the {{|UsageVar|}}<val>{{[-]}}ue of a {{|UsageVar|}}<var>{{[-]}}iable",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"--env-set-literal"}, Args: argSpec{Min: 1, Max: -1, Missing: []string{"a variable name and a value"}, Equals: true, EqualsPair: true, Check: checkPairs}, Def: Def{NeedsEnv: true, Title: "Set Value of Variable", SessionLocked: true, ConsoleSafe: true}},
		},
		Also: []string{"--env-set-literal="},
		Lines: []string{
			"{{|UsageCommand|}}--env-set-literal{{[-]}} {{|UsageVar|}}<var>=<val>{{[-]}}",
			"{{|UsageCommand|}}--env-set-literal={{[-]}}{{|UsageVar|}}<var>,<val>{{[-]}}",
			"	Set the literal {{|UsageVar|}}<val>{{[-]}}ue (written as given, quotes included) of a {{|UsageVar|}}<var>{{[-]}}iable (variable name is forced to UPPER CASE)",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"--env-set-lower-literal"}, Args: argSpec{Min: 1, Max: -1, Missing: []string{"a variable name and a value"}, Equals: true, EqualsPair: true, Check: checkPairs}, Def: Def{NeedsEnv: true, Title: "Set Value of Variable", SessionLocked: true, ConsoleSafe: true}},
		},
		Also: []string{"--env-set-lower-literal="},
		Lines: []string{
			"{{|UsageCommand|}}--env-set-lower-literal{{[-]}} {{|UsageVar|}}<var>=<val>{{[-]}}",
			"{{|UsageCommand|}}--env-set-lower-literal={{[-]}}{{|UsageVar|}}<var>,<val>{{[-]}}",
			"	Set the literal {{|UsageVar|}}<val>{{[-]}}ue (written as given, quotes included) of a {{|UsageVar|}}<var>{{[-]}}iable",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"--env-edit"}, Args: argSpec{Min: 1, Max: 1, Missing: []string{"a variable name"}}, Def: Def{Title: "Edit Variable", ConsoleSafe: true, OwnProgram: true}},       // launches TUI; edit lock handles conflicts
			{Flags: []string{"--env-edit-lower"}, Args: argSpec{Min: 1, Max: 1, Missing: []string{"a variable name"}}, Def: Def{Title: "Edit Variable", ConsoleSafe: true, OwnProgram: true}}, // launches TUI; edit lock handles conflicts
		},
		Lines: []string{
			"{{|UsageCommand|}}--env-edit{{[-]}} {{|UsageVar|}}<var>{{[-]}}",
			"{{|UsageCommand|}}--env-edit{{[-]}} {{|UsageVar|}}<app>:<var>{{[-]}}",
			"	Open the value picker TUI for a {{|UsageVar|}}<var>{{[-]}}iable (upper-cased)",
			"{{|UsageCommand|}}--env-edit-lower{{[-]}} {{|UsageVar|}}<var>{{[-]}}",
			"{{|UsageCommand|}}--env-edit-lower{{[-]}} {{|UsageVar|}}<app>:<var>{{[-]}}",
			"	Open the value picker TUI for a {{|UsageVar|}}<var>{{[-]}}iable (preserve case)",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"-h", "--help"}, Args: argSpec{Parse: parseHelp}, Def: Def{Title: "Help", ConsoleSafe: true, NoComposeCheck: true}},
		},
		Lines: []string{
			"{{|UsageCommand|}}-h --help{{[-]}}",
			"	Show this usage information",
			"{{|UsageCommand|}}-h --help{{[-]}} {{|UsageOption|}}<option>{{[-]}}",
			"	Show the usage of the specified option",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"--man"}, Args: argSpec{Min: 1, Max: 1, Missing: []string{"an app name"}}, Def: Def{Title: "Application Documentation", ConsoleSafe: true, NoComposeCheck: true}},
		},
		Lines: []string{
			"{{|UsageCommand|}}--man{{[-]}} {{|UsageApp|}}<app>{{[-]}}",
			"	Show documentation for the app specified",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"--env-appfiles"}, Args: argSpec{Min: 1, Max: 1, Missing: []string{"an app name"}}, Def: Def{NeedsEnv: true, Title: "App Var Files", ConsoleSafe: true, NoComposeCheck: true}},
		},
		Lines: []string{
			"{{|UsageCommand|}}--env-appfiles{{[-]}} {{|UsageApp|}}<app>{{[-]}}",
			"	List all .env.app.* var files for the app specified",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"-l", "--list"}, Def: Def{NeedsEnv: true, Title: "List All Applications", ConsoleSafe: true}},
			{Flags: []string{"--list-added"}, Def: Def{NeedsEnv: true, Title: "List Added Applications", ConsoleSafe: true}},
			{Flags: []string{"--list-builtin"}, Def: Def{Title: "List Builtin Applications", ConsoleSafe: true}},
			{Flags: []string{"--list-deprecated"}, Def: Def{Title: "List Deprecated Applications", ConsoleSafe: true}},
			{Flags: []string{"--list-enabled"}, Def: Def{NeedsEnv: true, Title: "List Enabled Applications", ConsoleSafe: true}},
			{Flags: []string{"--list-disabled"}, Def: Def{NeedsEnv: true, Title: "List Disabled Applications", ConsoleSafe: true}},
			{Flags: []string{"--list-nondeprecated"}, Def: Def{Title: "List Non-Deprecated Applications", ConsoleSafe: true}},
			{Flags: []string{"--list-referenced"}, Def: Def{NeedsEnv: true, Title: "List Referenced Applications", ConsoleSafe: true}},
		},
		Lines: []string{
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
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"--app-template-extract"}, Args: argSpec{Min: 1, Max: 2, Missing: []string{"an app name"}}, Def: Def{Title: "Extract App Template", ConsoleSafe: true, NoComposeCheck: true}},
		},
		Lines: []string{
			"{{|UsageCommand|}}--app-template-extract{{[-]}} {{|UsageApp|}}<appname>{{[-]}} [{{|UsageOption|}}user:<subfolder>{{[-]}}]",
			"	Extract a bundled app template's folder into the user app templates folder (optional subfolder is purely organizational, auto-suffixed \".d\"). A user copy takes precedence over the bundled template while it exists -- useful for drafting/testing changes before a PR. Fails if the destination already exists; add {{|UsageOption|}}-f{{[-]}}/{{|UsageOption|}}--force{{[-]}} to wipe and re-extract it.",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"--app-template-new"}, Args: argSpec{Min: 1, Max: 3, Missing: []string{"an app name"}}, Def: Def{Title: "New App Template", ConsoleSafe: true, NoComposeCheck: true}},
		},
		Lines: []string{
			"{{|UsageCommand|}}--app-template-new{{[-]}} {{|UsageApp|}}<appname>{{[-]}} [{{|UsageOption|}}name:<display name>{{[-]}}] [{{|UsageOption|}}user:<subfolder>{{[-]}}]",
			"	Scaffold a brand-new app template in the user app templates folder from the .TEMPLATE reference. The optional display name is the one shown in menus, such as {{|UsageOption|}}\"name:My App\"{{[-]}}. The optional subfolder is purely organizational (its segments are auto-suffixed \".d\"); the app is still identified by its own folder name.",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"-p", "--prune"}, Def: Def{Title: "Docker Prune", SessionLocked: true, ConsoleSafe: true}},
		},
		Lines: []string{
			"{{|UsageCommand|}}-p --prune{{[-]}}",
			"	Remove unused docker resources",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"-r", "--remove"}, Args: argSpec{Max: -1, NoFilters: true}, Def: Def{NeedsEnv: true, Title: "Remove Application", SessionLocked: true, ConsoleSafe: true, AppsChanging: true}},
		},
		Lines: []string{
			"{{|UsageCommand|}}-r --remove{{[-]}}",
			"	Prompt to remove variables for all disabled apps",
			"{{|UsageCommand|}}-r --remove{{[-]}} {{|UsageApp|}}<app>{{[-]}} [{{|UsageApp|}}<app>{{[-]}} ...]{{[-]}}",
			"	Prompt to remove the variables for the app specified",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"-R", "--reset"}, Def: Def{Title: "Reset Actions", SessionLocked: true, ConsoleSafe: true, AppsChanging: true, ConfigChanging: true}},
		},
		Lines: []string{
			"{{|UsageCommand|}}-R --reset{{[-]}}",
			"	Resets {{|ApplicationName|}}${AppName}{{[-]}} to always process environment files. This is usually not needed unless you have modified application templates yourself.",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"--uninstall"}, Def: Def{Title: "Uninstall", ConsoleBlocked: true}},
		},
		Lines: []string{
			"{{|UsageCommand|}}--uninstall{{[-]}}",
			"	Uninstall {{|ApplicationName|}}${AppName}{{[-]}}",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"--server"}, Args: argSpec{Parse: parseServer}, Def: Def{Title: "Server Management", ConsoleBlocked: true}},
			{Flags: []string{"--server-daemon"}, Args: argSpec{Parse: parseRest}, Def: Def{Title: "Server Daemon", ConsoleBlocked: true, OwnProgram: true}},
		},
		Also: []string{"--disconnect"},
		Lines: []string{
			"{{|UsageCommand|}}--server{{[-]}} [{{|UsageOption|}}status{{[-]}}]",
			"	Show the server status.",
			"{{|UsageCommand|}}--server{{[-]}} {{|UsageOption|}}start{{[-]}} [{{|UsageVar|}}<sshPort>{{[-]}} [{{|UsageVar|}}<webPort>{{[-]}}]]",
			"	Start the server daemon in the background. Port args override the config file; 0 leaves that server off.",
			"{{|UsageCommand|}}--server{{[-]}} {{|UsageOption|}}start-ssh{{[-]}} [{{|UsageVar|}}<sshPort>{{[-]}}]",
			"{{|UsageCommand|}}--server{{[-]}} {{|UsageOption|}}start-web{{[-]}} [{{|UsageVar|}}<webPort>{{[-]}}]",
			"	Start the server daemon with only its SSH or its web server, whatever the config file says.",
			"{{|UsageCommand|}}--server{{[-]}} {{|UsageOption|}}stop{{[-]}} [{{|UsageVar|}}<port>{{[-]}}]",
			"	Stop the running server daemon. Specify a port (SSH or web) to stop a specific instance.",
			"{{|UsageCommand|}}--server{{[-]}} {{|UsageOption|}}restart{{[-]}} [{{|UsageVar|}}<port>{{[-]}} [{{|UsageVar|}}<newSshPort>{{[-]}} [{{|UsageVar|}}<newWebPort>{{[-]}}]]]",
			"	Stop and restart the server daemon, or start it if it isn't running. Optionally target a specific instance by port (SSH or web) and override ports for the new instance. Use 0 or \"\" to target the single running instance when changing ports without specifying a target port.",
			"{{|UsageCommand|}}--server{{[-]}} {{|UsageOption|}}disconnect{{[-]}} [{{|UsageOption|}}all{{[-]}}|{{|UsageOption|}}web{{[-]}}|{{|UsageOption|}}ssh{{[-]}}|{{|UsageVar|}}<port>{{[-]}}|{{|UsageVar|}}<ip>{{[-]}}]",
			"	Same as {{|UsageCommand|}}--disconnect{{[-]}}.",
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
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"-s", "--status"}, Args: argSpec{Min: 1, Max: -1, Missing: []string{"one or more application names"}, NoFilters: true}, Def: Def{NeedsEnv: true, Title: "Application Status", ConsoleSafe: true}},
		},
		Lines: []string{
			"{{|UsageCommand|}}-s --status{{[-]}} {{|UsageApp|}}<app>{{[-]}} [{{|UsageApp|}}<app>{{[-]}} ...]{{[-]}}",
			"	Returns the enabled/disabled status for the app specified",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"--status-disable"}, Args: argSpec{Min: 1, Max: -1, Missing: []string{"one or more application names"}, NoFilters: true}, Def: Def{NeedsEnv: true, Title: "Disable Application", SessionLocked: true, ConsoleSafe: true, AppsChanging: true}},
			{Flags: []string{"--status-enable"}, Args: argSpec{Min: 1, Max: -1, Missing: []string{"one or more application names"}, NoFilters: true}, Def: Def{NeedsEnv: true, Title: "Enable Application", SessionLocked: true, ConsoleSafe: true, AppsChanging: true}},
		},
		Lines: []string{
			"{{|UsageCommand|}}--status-disable{{[-]}} {{|UsageApp|}}<app>{{[-]}} [{{|UsageApp|}}<app>{{[-]}} ...]{{[-]}}",
			"	Disable the app specified",
			"{{|UsageCommand|}}--status-enable{{[-]}} {{|UsageApp|}}<app>{{[-]}} [{{|UsageApp|}}<app>{{[-]}} ...]{{[-]}}",
			"	Enable the app specified",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"-t", "--test"}, Args: argSpec{Min: 1, Max: 1, Missing: []string{"a test name"}}},
		},
		Lines: []string{
			"{{|UsageCommand|}}-t --test{{[-]}} {{|UsageFile|}}<test_name>{{[-]}}",
			"	For developers: run the Go tests with that name, in the source folder this is started in",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"-T", "--theme"}, Args: argSpec{Max: 2}, Def: Def{Title: "Set Theme", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-list"}, Def: Def{Title: "List Themes", ConsoleSafe: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-table"}, Def: Def{Title: "List Themes", ConsoleSafe: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-lines", "--theme-line"}, Args: argSpec{Max: 1}, Def: Def{Title: "Turning on line drawing characters.", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-no-lines", "--theme-no-line"}, Args: argSpec{Max: 1}, Def: Def{Title: "Turning off line drawing characters.", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-borders", "--theme-border"}, Args: argSpec{Max: 1}, Def: Def{Title: "Turning on borders.", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-no-borders", "--theme-no-border"}, Args: argSpec{Max: 1}, Def: Def{Title: "Turning off borders.", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-large-buttons"}, Args: argSpec{Max: 1}, Def: Def{Title: "Turning on large buttons.", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-no-large-buttons"}, Args: argSpec{Max: 1}, Def: Def{Title: "Turning off large buttons.", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-large-titlebars"}, Args: argSpec{Max: 1}, Def: Def{Title: "Turning on large title bars.", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-no-large-titlebars"}, Args: argSpec{Max: 1}, Def: Def{Title: "Turning off large title bars.", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-shadows", "--theme-shadow"}, Args: argSpec{Max: 1}, Def: Def{Title: "Turning on shadows.", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-no-shadows", "--theme-no-shadow"}, Args: argSpec{Max: 1}, Def: Def{Title: "Turning off shadows.", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-shadow-level"}, Args: argSpec{Max: 2}, Def: Def{Title: "Set Shadow Level", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-scrollbar", "--theme-scrollbars"}, Args: argSpec{Max: 1}, Def: Def{Title: "Turning on scrollbars.", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-no-scrollbar", "--theme-no-scrollbars"}, Args: argSpec{Max: 1}, Def: Def{Title: "Turning off scrollbars.", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-spinner", "--theme-spinners"}, Args: argSpec{Max: 1}, Def: Def{Title: "Turning on spinners.", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-no-spinner", "--theme-no-spinners"}, Args: argSpec{Max: 1}, Def: Def{Title: "Turning off spinners.", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-spinner-speed"}, Args: argSpec{Max: 2}, Def: Def{Title: "Set Spinner Speed", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-refresh-rate"}, Args: argSpec{Max: 2}, Def: Def{Title: "Set Refresh Rate", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-border-color"}, Args: argSpec{Max: 2}, Def: Def{Title: "Set Border Color", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-dialog-title"}, Args: argSpec{Max: 2}, Def: Def{Title: "Set Dialog Title Align", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-submenu-title"}, Args: argSpec{Max: 2}, Def: Def{Title: "Set Submenu Title Align", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-panel-title"}, Args: argSpec{Max: 2}, Def: Def{Title: "Set Panel Title Align", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-checkbox-brackets"}, Args: argSpec{Max: 2}, Def: Def{Title: "Set Checkbox Brackets Mode", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-radio-brackets"}, Args: argSpec{Max: 2}, Def: Def{Title: "Set Radio Brackets Mode", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-menu-brackets"}, Args: argSpec{Max: 1}, Def: Def{Title: "Turning on menu brackets.", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-no-menu-brackets"}, Args: argSpec{Max: 1}, Def: Def{Title: "Turning off menu brackets.", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-tab-layout"}, Args: argSpec{Max: 2}, Def: Def{Title: "Set Tab Layout", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-logo"}, Args: argSpec{Max: 2}, Def: Def{Title: "Set Logo Mode", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-status-bar-size"}, Args: argSpec{Max: 2}, Def: Def{Title: "Set Status Bar Size", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-markdown-hyperlinks"}, Args: argSpec{Max: 2}, Def: Def{Title: "Set Markdown Hyperlinks Mode", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-hyperlinks"}, Args: argSpec{Max: 2}, Def: Def{Title: "Set Hyperlinks Mode", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-show-preview"}, Args: argSpec{Max: 1}, Def: Def{Title: "Showing the Appearance Settings preview panel by default.", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-no-show-preview"}, Args: argSpec{Max: 1}, Def: Def{Title: "Hiding the Appearance Settings preview panel by default.", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-pane-layout"}, Args: argSpec{Max: 2}, Def: Def{Title: "Set Theme/Tint Layout", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-extract"}, Args: argSpec{Min: 1, Max: 3, Missing: []string{"a theme name"}}, Def: Def{Title: "Extract Theme", ConsoleSafe: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-extract-all"}, Args: argSpec{Max: 1}, Def: Def{Title: "Extract All Themes", ConsoleSafe: true, NoComposeCheck: true}},
		},
		Lines: []string{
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
			"{{|UsageCommand|}}--theme-large-titlebars{{[-]}} | {{|UsageCommand|}}--theme-no-large-titlebars{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			"	Turn large (bordered) title bars on or off in the GUI",
			"{{|UsageCommand|}}--theme-shadows{{[-]}} | {{|UsageCommand|}}--theme-no-shadows{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			"	Turn shadows on or off in the GUI",
			"{{|UsageCommand|}}--theme-shadow-level{{[-]}} {{|UsageOption|}}<level>{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			"	Set the shadow level (0-4 or off/light/medium/dark/solid)",
			"{{|UsageCommand|}}--theme-scrollbars{{[-]}} | {{|UsageCommand|}}--theme-no-scrollbars{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			"	Turn the scrollbar on or off in the GUI",
			"{{|UsageCommand|}}--theme-spinners{{[-]}} | {{|UsageCommand|}}--theme-no-spinners{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			"	Turn the CLI spinner on or off",
			"{{|UsageCommand|}}--theme-spinner-speed{{[-]}} {{|UsageOption|}}<ms>{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			"	Set spinner frame speed in milliseconds (50-5000, default ${SpinnerSpeed})",
			"{{|UsageCommand|}}--theme-refresh-rate{{[-]}} {{|UsageOption|}}<ms>{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			"	Set screen repaint interval in milliseconds (16-1000, default ${RefreshRate})",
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
			"{{|UsageCommand|}}--theme-logo{{[-]}} {{|UsageOption|}}<mode>{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			"	Set how the status bar shows the application name ({{|UsageOption|}}text{{[-]}}, {{|UsageOption|}}original{{[-]}}, {{|UsageOption|}}autocolor{{[-]}}, or {{|UsageOption|}}theme{{[-]}}); the logo needs a terminal that shows images",
			"{{|UsageCommand|}}--theme-status-bar-size{{[-]}} {{|UsageOption|}}<size>{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			"	Set the status bar's fewest rows ({{|UsageOption|}}small{{[-]}} 1, {{|UsageOption|}}medium{{[-]}} 2, or {{|UsageOption|}}large{{[-]}} 3); a narrow terminal adds more",
			"{{|UsageCommand|}}--theme-markdown-hyperlinks{{[-]}} {{|UsageOption|}}<mode>{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			"	Set markdown hyperlink rendering ({{|UsageOption|}}off{{[-]}}, {{|UsageOption|}}inline{{[-]}}, or {{|UsageOption|}}auto{{[-]}})",
			"{{|UsageCommand|}}--theme-hyperlinks{{[-]}} {{|UsageOption|}}<mode>{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			"	Set DS2's own console/path hyperlink rendering ({{|UsageOption|}}off{{[-]}}, {{|UsageOption|}}inline{{[-]}}, or {{|UsageOption|}}auto{{[-]}})",
			"{{|UsageCommand|}}--theme-show-preview{{[-]}} | {{|UsageCommand|}}--theme-no-show-preview{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			"	Show or hide the Appearance Settings preview panel by default",
			"{{|UsageCommand|}}--theme-pane-layout{{[-]}} {{|UsageOption|}}<layout>{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}]",
			"	Set the layout of Appearance Settings' Theme/Tint/Overrides panes ({{|UsageOption|}}maximized{{[-]}}, {{|UsageOption|}}sidebyside{{[-]}}, or {{|UsageOption|}}stacked{{[-]}})",
			"{{|UsageCommand|}}--theme-extract{{[-]}} {{|UsageTheme|}}<themename>{{[-]}} [{{|UsageOption|}}<destdir>{{[-]}} [{{|UsageOption|}}<filename>{{[-]}}]]",
			"	Extract a theme to a file (use {{|UsageTheme|}}user:<name>{{[-]}} for user themes; {{|UsageOption|}}user:{{[-]}} as destdir for the user themes folder). An existing file is only replaced with {{|UsageCommand|}}-f{{[-]}}.",
			"{{|UsageCommand|}}--theme-extract-all{{[-]}} [{{|UsageOption|}}<destdir>{{[-]}}]",
			"	Extract all embedded themes to a directory (use {{|UsageOption|}}user:{{[-]}} for the user themes folder). Existing files are only replaced with {{|UsageCommand|}}-f{{[-]}}.",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"--tint"}, Args: argSpec{Max: 3, Check: checkTintScope(1)}, Def: Def{Title: "Set ANSI Palette Tint", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
			{Flags: []string{"--tint-list"}, Args: argSpec{Max: -1}, Def: Def{Title: "List Tint Schemes", ConsoleSafe: true, NoComposeCheck: true}},
			{Flags: []string{"--tint-table"}, Args: argSpec{Max: -1}, Def: Def{Title: "Tint Schemes Table", ConsoleSafe: true, NoComposeCheck: true}},
		},
		Lines: []string{
			"{{|UsageCommand|}}--tint{{[-]}}",
			"	Show the current ANSI palette tint status for local/ssh/web",
			"{{|UsageCommand|}}--tint{{[-]}} {{|UsageOption|}}<ref>{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}] [{{|UsageOption|}}<menu|programbox|cli|a,b,c>{{[-]}}]",
			"	Set an ANSI palette tint. Connection type and element may be given in either order; either or both may be omitted, meaning all. A trailing \":\" (e.g. \"programbox:\") is accepted but not required. <ref> is one of:",
			"	{{|UsageOption|}}<scheme-name>{{[-]}} -- searches {{|UsageOption|}}user:{{[-]}}, then {{|UsageOption|}}embedded:{{[-]}}, then {{|UsageOption|}}repo:{{[-]}} (below) for a matching name, using whichever is found first",
			"	{{|UsageOption|}}user:<name>{{[-]}} -- a scheme file in the user tint folder",
			"	{{|UsageOption|}}embedded:<name>{{[-]}} -- one of DS2's own bundled base16 schemes",
			"	{{|UsageOption|}}repo:<scheme-name>{{[-]}} -- downloads a ${TintedThemingLink} scheme (see --tint-list/--tint-table). Prefix <scheme-name> with {{|UsageOption|}}base16-{{[-]}}/{{|UsageOption|}}base24-{{[-]}} (tinty's own scheme-ID form, e.g. base16-mocha) to force which of the two",
			"	{{|UsageOption|}}file:<path>{{[-]}} -- a local base16 scheme YAML file",
			"	{{|UsageOption|}}\"\"{{[-]}} or {{|UsageOption|}}none:{{[-]}} -- clears the tint",
			"	{{|UsageOption|}}menu{{[-]}} is DS2's own menus/dialogs/panels; {{|UsageOption|}}programbox{{[-]}} is a streamed command dialog's output; {{|UsageOption|}}cli{{[-]}} is a bare, non-interactive invocation, only ever meaningful for {{|UsageOption|}}local{{[-]}}. {{|UsageOption|}}cli{{[-]}} is silently skipped for ssh/web when the connection type is omitted or {{|UsageOption|}}all{{[-]}}, but an error if a connection type other than {{|UsageOption|}}local{{[-]}} is named explicitly alongside it.",
			"{{|UsageCommand|}}--tint-list{{[-]}} [{{|UsageOption|}}<repo:|user:|embedded:|all:>{{[-]}} ...] [{{|UsageOption|}}<search-word>{{[-]}} ...]",
			"	List scheme names as {{|UsageOption|}}base16-{{[-]}}/{{|UsageOption|}}base24-{{[-]}}<scheme-name>, from the given source(s) (default: all; args may repeat, mix commas and spaces, and come in any order). More than one source prefixes each name \"<source>:\" to stay unambiguous. Every search word given must match a whole word (case-insensitive) in the slug; a bare {{|UsageOption|}}base16{{[-]}}/{{|UsageOption|}}base24{{[-]}} word narrows by system instead (e.g. {{|UsageCommand|}}--tint-list{{[-]}} {{|UsageOption|}}repo:{{[-]}} {{|UsageOption|}}ayu{{[-]}} {{|UsageOption|}}base24{{[-]}}).",
			"{{|UsageCommand|}}--tint-table{{[-]}} [{{|UsageOption|}}<repo:|user:|embedded:|all:>{{[-]}} ...] [{{|UsageOption|}}<search-word>{{[-]}} ...]",
			"	Show a table of schemes: slug, description, base16/base24 availability, from the given source(s) (default: all; args may repeat, mix commas and spaces, and come in any order). Every search word given must match a whole word somewhere in the scheme's metadata (slug, name, variant, or author -- e.g. {{|UsageCommand|}}--tint-table{{[-]}} {{|UsageOption|}}ayu dark{{[-]}} or {{|UsageOption|}}Kempson,light{{[-]}}). More than one source adds a Source column.",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"--theme-tint"}, Args: argSpec{Max: 2, Check: checkTintScope(0)}, Def: Def{Title: "Enable ANSI Palette Tint", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-no-tint"}, Args: argSpec{Max: 2, Check: checkTintScope(0)}, Def: Def{Title: "Disable ANSI Palette Tint", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
		},
		Lines: []string{
			"{{|UsageCommand|}}--theme-tint{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}] [{{|UsageOption|}}<menu|programbox|cli|a,b,c>{{[-]}}]",
			"	Enable an already-configured ANSI palette tint. Either arg may be omitted (meaning all) or given in either order. A trailing \":\" on an element (e.g. \"programbox:\") is accepted but not required.",
			"{{|UsageCommand|}}--theme-no-tint{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}] [{{|UsageOption|}}<menu|programbox|cli|a,b,c>{{[-]}}]",
			"	Disable an already-configured ANSI palette tint without discarding it. Same optional, either-order args as --theme-tint.",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"--ansi-override"}, Args: argSpec{Min: 2, Max: 4, Missing: []string{"a color slot name", `a value (a color, or "none" to clear)`}, Check: checkTintScope(2)}, Def: Def{Title: "Set ANSI Color Override", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
		},
		Lines: []string{
			"{{|UsageCommand|}}--ansi-override{{[-]}} {{|UsageOption|}}<slot>{{[-]}} {{|UsageOption|}}<value>{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}] [{{|UsageOption|}}<menu|programbox|cli|a,b,c>{{[-]}}]",
			"	Override one of the palette's colors directly, independent of any tint. Connection type and element may be given in either order; no connection type means all, and no element means {{|UsageOption|}}menu{{[-]}}.",
			"	  {{|UsageOption|}}<slot>{{[-]}}: black, red, green, yellow, blue, magenta, cyan, white, or bright-<one of those>; or a base16/base24 slot name (base08 for red, etc.)",
			"	  {{|UsageOption|}}<value>{{[-]}}: a color name, a hex color such as {{|UsageOption|}}ff8800{{[-]}} (with its #, put it in quotes for the shell), or {{|UsageOption|}}none{{[-]}} to clear it",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"--theme-ansi-override"}, Args: argSpec{Max: 2, Check: checkTintScope(0)}, Def: Def{Title: "Enable ANSI Color Overrides", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
			{Flags: []string{"--theme-no-ansi-override"}, Args: argSpec{Max: 2, Check: checkTintScope(0)}, Def: Def{Title: "Disable ANSI Color Overrides", ConsoleSafe: true, ConfigChanging: true, NoComposeCheck: true}},
		},
		Lines: []string{
			"{{|UsageCommand|}}--theme-ansi-override{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}] [{{|UsageOption|}}<menu|programbox|cli|a,b,c>{{[-]}}]",
			"	Enable already-configured ANSI color overrides. Either arg may be omitted (meaning all) or given in either order. A trailing \":\" on an element (e.g. \"programbox:\") is accepted but not required.",
			"{{|UsageCommand|}}--theme-no-ansi-override{{[-]}} [{{|UsageOption|}}<local|ssh|web|all|a,b,c>{{[-]}}] [{{|UsageOption|}}<menu|programbox|cli|a,b,c>{{[-]}}]",
			"	Disable ANSI color overrides without discarding them. Same optional, either-order args as --theme-ansi-override.",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			// RequiresSudo: an update can come from anyone's repository (see
			// update.ParseRepoAndRef), and what it brings runs here: DS2's own
			// program, or templates that end up in the compose files.
			{Flags: []string{"-u", "--update"}, Args: argSpec{Max: 2}, Def: Def{Title: "Update", ConsoleSafe: true, AppsChanging: true, RequiresSudo: true}},
			{Flags: []string{"--update-app"}, Args: argSpec{Max: 1}, Def: Def{Title: "Update App", ConsoleSafe: true, AppsChanging: true, RequiresSudo: true}},
			{Flags: []string{"--update-templates"}, Args: argSpec{Max: 1}, Def: Def{Title: "Update Templates", ConsoleSafe: true, AppsChanging: true, RequiresSudo: true}},
		},
		Lines: []string{
			"{{|UsageCommand|}}-u --update{{[-]}} [{{|UsageBranch|}}<AppVersionOrChannel>{{[-]}} [{{|UsageBranch|}}<TemplateBranch>{{[-]}}]]",
			"	Update {{|ApplicationName|}}${AppName}{{[-]}} and {{|ApplicationName|}}DockSTARTer-Templates{{[-]}}. Optionally specify version/channel and template branch.",
			"{{|UsageCommand|}}--update-app{{[-]}} [{{|UsageBranch|}}<AppVersionOrChannel>{{[-]}}]",
			"	Update {{|ApplicationName|}}${AppName}{{[-]}} only. Optionally specify a version like 'v2.0.0.1' or a channel like 'testing'.",
			"{{|UsageCommand|}}--update-templates{{[-]}} [{{|UsageBranch|}}<TemplateBranch>{{[-]}}]",
			"	Update {{|ApplicationName|}}DockSTARTer-Templates{{[-]}} only. Optionally specify a branch.",
			"",
			"	Any of the above accept {{|UsageBranch|}}<owner>[/<repo>]@<ref>{{[-]}} in place of a bare version/branch to update from a fork instead of the official repo, e.g. '{{|UsageBranch|}}someuser@my-branch{{[-]}}' or '{{|UsageBranch|}}someuser/DockSTARTer-Templates@my-branch{{[-]}}'. A trailing '{{|UsageBranch|}}@{{[-]}}' with nothing after it (e.g. '{{|UsageBranch|}}someuser@{{[-]}}') switches repos while keeping the normal default branch/channel. A leading '{{|UsageBranch|}}@{{[-]}}' with nothing before it (e.g. '{{|UsageBranch|}}@main{{[-]}}', or just '{{|UsageBranch|}}@{{[-]}}' alone) explicitly means the official repo.",
			"",
			"	Omitting the argument entirely repeats whichever repo is currently in play -- for {{|UsageCommand|}}--update-templates{{[-]}}, whatever a prior explicit call last switched to; for {{|UsageCommand|}}--update-app{{[-]}}/{{|UsageCommand|}}-u{{[-]}}'s app version, whichever repo the running binary was actually built from. The leading-'@' form above forces back to the official repo either way without having to remember/retype a branch name.",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"--setcap"}, Def: Def{Title: "Grant File Capabilities", ConsoleBlocked: true}},
			{Flags: []string{"--config-setcap"}, Def: Def{Title: "Enable File Capabilities", ConsoleBlocked: true}},
			{Flags: []string{"--config-no-setcap"}, Def: Def{Title: "Disable File Capabilities", ConsoleBlocked: true}},
		},
		Lines: []string{
			"{{|UsageCommand|}}--setcap{{[-]}}",
			"	Offer to grant the {{|UsageVar|}}CAP_CHOWN{{[-]}}/{{|UsageVar|}}CAP_FOWNER{{[-]}} Linux file capabilities to the {{|ApplicationName|}}${AppName}{{[-]}} binary (via '{{|UsageCommand|}}sudo setcap{{[-]}}'), so permission fixes never need '{{|UsageCommand|}}sudo{{[-]}}'. Combine with {{|UsageOption|}}-y{{[-]}} for scripted setup. Re-applied automatically after updates.",
			"{{|UsageCommand|}}--config-setcap{{[-]}}",
			"	Enable and apply the capability grant directly, without asking.",
			"{{|UsageCommand|}}--config-no-setcap{{[-]}}",
			"	Disable the capability grant and remove it from the binary.",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"-V", "--version"}, Args: argSpec{Max: 2}, Def: Def{Title: "Version", ConsoleSafe: true, NoComposeCheck: true}},
		},
		Lines: []string{
			"{{|UsageCommand|}}-V --version{{[-]}} [{{|UsageBranch|}}<AppVersionOrChannel>{{[-]}} [{{|UsageBranch|}}<TemplateBranch>{{[-]}}]]",
			"	Display version information. With a version, channel or branch, as {{|UsageCommand|}}-u{{[-]}} takes them, display the newest version there instead.",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"--sysinfo"}, Def: Def{Title: "System Info", ConsoleSafe: true, NoComposeCheck: true}},
		},
		Lines: []string{
			"{{|UsageCommand|}}--sysinfo{{[-]}}",
			"	Display diagnostic system info (versions, paths, user info) -- the same info shown in a fatal-crash report. Handy for troubleshooting issues that don't produce an actual crash.",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"--print-version"}, Def: Def{Title: "Print Version", ConsoleSafe: true, NoComposeCheck: true}},
		},
		Lines: []string{
			"{{|UsageCommand|}}--print-version{{[-]}}",
			"	Print the raw {{|ApplicationName|}}${AppName}{{[-]}} version string and exit. Suitable for scripting.",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"--print-templates-version"}, Def: Def{Title: "Print Templates Version", ConsoleSafe: true, NoComposeCheck: true}},
		},
		Lines: []string{
			"{{|UsageCommand|}}--print-templates-version{{[-]}}",
			"	Print the raw {{|ApplicationName|}}DockSTARTer-Templates{{[-]}} version string and exit. Suitable for scripting.",
		},
	},
	{
		Section: usageCLI,
		Commands: []command{
			{Flags: []string{"-i", "--install"}, Def: Def{Title: "Install", ConsoleSafe: true}},
			{Flags: []string{"--config-pm"}, Args: argSpec{Min: 1, Max: 1, Missing: []string{"a package manager name"}}, Def: Def{Title: "Select Package Manager", ConsoleSafe: true}},
			{Flags: []string{"--config-pm-auto"}, Def: Def{Title: "Select Package Manager", ConsoleSafe: true}},
			{Flags: []string{"--config-pm-list"}, Def: Def{Title: "List Known Package Managers", ConsoleSafe: true}},
			{Flags: []string{"--config-pm-table"}, Def: Def{Title: "List Known Package Managers", ConsoleSafe: true}},
			{Flags: []string{"--config-pm-existing-list"}, Def: Def{Title: "List Existing Package Managers", ConsoleSafe: true}},
			{Flags: []string{"--config-pm-existing-table"}, Def: Def{Title: "List Existing Package Managers", ConsoleSafe: true}},
		},
		Lines: []string{
			"{{|UsageCommand|}}-i --install{{[-]}}",
			"	Deprecated, does nothing: the only dependency is {{|UsageCommand|}}docker{{[-]}}. Kept so scripts written for {{|ApplicationName|}}DockSTARTer{{[-]}} still run.",
			"{{|UsageCommand|}}--config-pm{{[-]}}",
			"{{|UsageCommand|}}--config-pm-auto{{[-]}}",
			"{{|UsageCommand|}}--config-pm-list{{[-]}}",
			"{{|UsageCommand|}}--config-pm-table{{[-]}}",
			"{{|UsageCommand|}}--config-pm-existing-list{{[-]}}",
			"{{|UsageCommand|}}--config-pm-existing-table{{[-]}}",
			"	Deprecated, do nothing: package manager configuration is no longer needed. Kept so scripts written for {{|ApplicationName|}}DockSTARTer{{[-]}} still run.",
		},
	},
	{
		Section: usageMenu,
		Commands: []command{
			{Flags: []string{"--edit-global"}, Def: Def{Title: "Edit Global Variables", ConsoleSafe: true, OwnProgram: true}},       // launches TUI; edit lock handles conflicts
			{Flags: []string{"--start-edit-global"}, Def: Def{Title: "Edit Global Variables", ConsoleSafe: true, OwnProgram: true}}, // launches TUI; edit lock handles conflicts
		},
		Lines: []string{
			"{{|UsageCommand|}}--edit-global{{[-]}}",
			"	Open the global environment variables editor (root session).",
			"{{|UsageCommand|}}--start-edit-global{{[-]}}",
			"	Open the global environment variables editor (restore nav stack).",
		},
	},
	{
		Section: usageMenu,
		Commands: []command{
			{Flags: []string{"--edit-app"}, Args: argSpec{Min: 1, Max: 1, Missing: []string{"an app name"}}, Def: Def{Title: "Edit App Variables", ConsoleSafe: true, OwnProgram: true}},       // launches TUI; edit lock handles conflicts
			{Flags: []string{"--start-edit-app"}, Args: argSpec{Min: 1, Max: 1, Missing: []string{"an app name"}}, Def: Def{Title: "Edit App Variables", ConsoleSafe: true, OwnProgram: true}}, // launches TUI; edit lock handles conflicts
		},
		Lines: []string{
			"{{|UsageCommand|}}--edit-app{{[-]}} {{|UsageApp|}}<app>{{[-]}}",
			"	Open the environment variables editor for the specified app (root session).",
			"{{|UsageCommand|}}--start-edit-app{{[-]}} {{|UsageApp|}}<app>{{[-]}}",
			"	Open the environment variables editor for the specified app (restore nav stack).",
		},
	},
	{
		Section: usageMenu,
		Commands: []command{
			{Flags: []string{"-M", "--menu"}, Args: argSpec{Parse: parseMenu}, Def: Def{Title: "Menu", ConsoleSafe: true, OwnProgram: true}}, // launches TUI; edit lock handles conflicts
		},
		Lines: []string{
			"{{|UsageCommand|}}-M --menu{{[-]}}",
			"	Start the menu system. This is the same as typing '{{|UsageCommand|}}${AppCmd}{{[-]}}'.",
			"{{|UsageCommand|}}-M --menu{{[-]}} < {{|UsageOption|}}page{{[-]}} >{{[-]}}",
			"	Load the page as the root (no Back button, Exit goes to shell).",
			"{{|UsageCommand|}}-M --menu{{[-]}} < {{|UsageOption|}}start-page{{[-]}} >{{[-]}}",
			"	Load the page with full navigation history (Back returns to parent).",
			"	Pages: {{|UsageOption|}}main{{[-]}} | {{|UsageOption|}}config{{[-]}} | {{|UsageOption|}}options{{[-]}} | {{|UsageOption|}}server{{[-]}}",
			"	       {{|UsageOption|}}appearance{{[-]}} (also: {{|UsageOption|}}display{{[-]}} | {{|UsageOption|}}theme{{[-]}} | {{|UsageOption|}}options-display{{[-]}} | {{|UsageOption|}}options-theme{{[-]}})",
			"	       {{|UsageOption|}}app-select{{[-]}} (also: {{|UsageOption|}}select{{[-]}} | {{|UsageOption|}}config-app-select{{[-]}})",
		},
	},
	{
		Section: usageMenu,
		Commands: []command{
			{Flags: []string{"-S", "--select"}, Def: Def{Title: "Select Applications", ConsoleSafe: true, OwnProgram: true}}, // launches TUI; edit lock handles conflicts
			{Flags: []string{"--menu-config-app-select", "--menu-app-select"}, Def: Def{OwnProgram: true}},
		},
		Lines: []string{
			"{{|UsageCommand|}}-S --select{{[-]}}",
			"	Load the {{|UsagePage|}}Application Selection{{[-]}} page in the menu.",
		},
	},
}
