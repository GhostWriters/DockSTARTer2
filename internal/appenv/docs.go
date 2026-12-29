package appenv

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
)

// appDocsURL is where the app pages are on the documentation site.
const appDocsURL = "https://dockstarter.com/apps/"

// appDocLink matches the target of a markdown link to another app's page:
// "../sonarr/README.md" as in the templates repo, or "sonarr.md" as on the
// documentation site.
var appDocLink = regexp.MustCompile(`\]\((?:\.\./([A-Za-z0-9]+)/README|([A-Za-z0-9]+))\.md(#[^)\s]*)?\)`)

// GetAppMarkdown retrieves the markdown documentation for a given application.
// appName can be a base name or an instance name (e.g., "RADARR" or "RADARR__4K").
// Returns the documentation content as a string, without its front matter, and
// with links to other apps' pages leading to the documentation site.
func GetAppMarkdown(ctx context.Context, appName string) (string, error) {
	if appName == "" {
		return "", fmt.Errorf("application name is empty")
	}

	appUpper := strings.ToUpper(appName)
	if !IsAppNameValid(appUpper) {
		return "", fmt.Errorf("invalid application name: %s", appName)
	}

	if !IsAppBuiltIn(appUpper) {
		return "", fmt.Errorf("application is not a built-in template: %s", appName)
	}

	LogAppTemplateOverride(ctx, appUpper)
	docPath := TemplateFile(appUpper, "README.md")

	if _, err := os.Stat(docPath); os.IsNotExist(err) {
		return "", fmt.Errorf("documentation not found for app: %s", appName)
	}

	content, err := os.ReadFile(docPath)
	if err != nil {
		return "", fmt.Errorf("failed to read documentation file for app %s: %w", appName, err)
	}

	return linkAppDocs(stripFrontMatter(string(content))), nil
}

// linkAppDocs makes the links to other apps' pages lead to the documentation
// site, as a relative link has nowhere to go in a terminal.
func linkAppDocs(doc string) string {
	return appDocLink.ReplaceAllString(doc, "]("+appDocsURL+"$1$2/$3)")
}

// stripFrontMatter removes a YAML front matter block (a "---" line at the
// very start, through the next "---" or "..." line) and the blank lines
// after it, which glamour would draw as a rule and a heading. An unclosed
// block is left as is.
func stripFrontMatter(doc string) string {
	lines := strings.SplitAfter(doc, "\n")
	if len(lines) == 0 || strings.TrimRight(lines[0], " \t\r\n") != "---" {
		return doc
	}
	for i := 1; i < len(lines); i++ {
		switch strings.TrimRight(lines[i], " \t\r\n") {
		case "---", "...":
			rest := lines[i+1:]
			for len(rest) > 0 && strings.TrimSpace(rest[0]) == "" {
				rest = rest[1:]
			}
			return strings.Join(rest, "")
		}
	}
	return doc
}
