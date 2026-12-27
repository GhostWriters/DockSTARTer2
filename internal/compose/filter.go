package compose

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/GhostWriters/semstyle"
	"github.com/compose-spec/compose-go/v2/types"

	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/version"
)

// A filter word picks services by key: key:value, key:+value or key:-value, with a
// comma list of values ("=" may stand for ":"). A plain app name is a bare service:
// word. A lone "+" or "-" splits the words into groups, combined left to right: each group
// starts as every service; its bare words keep only the services they match (words
// with the same key forming one list), then its "+" words add services and its "-"
// words remove them, in order; then "+" adds the next group's services to the result and
// "-" removes them. A leading "+" or "-" applies to every service.

// filterKeys are the keys a filter word can have.
var filterKeys = []string{"service"}

// filterResult is what a list of filter words resolves to.
type filterResult struct {
	Names   []string          // the services left, sorted
	Removed map[string]string // service → the "-" word or group that removed it, unless it's in Names
}

// hasFilterWords reports whether args holds filter syntax: a lone "+" or "-", or a
// word with a key.
func hasFilterWords(args []string) bool {
	return slices.ContainsFunc(args, func(arg string) bool { return isSetOperator(arg) || isKeyWord(arg) })
}

// IsFilterWord reports whether arg is filter syntax a command that doesn't take filters
// should refuse: a lone "+" or "-", or a word with a filter key (service:…).
func IsFilterWord(arg string) bool {
	if isSetOperator(arg) {
		return true
	}
	if i := strings.IndexAny(arg, ":="); i > 0 {
		return slices.Contains(filterKeys, strings.ToLower(arg[:i]))
	}
	return false
}

func isSetOperator(arg string) bool { return arg == "+" || arg == "-" }

func isKeyWord(arg string) bool { return strings.ContainsAny(arg, ":=") }

// The filter's messages are themed: filterTyped for what the user typed, filterService
// for a service, filterFlag for a flag to add or drop.
func filterTyped(s string) string   { return "{{|UserCommand|}}" + s + "{{[-]}}" }
func filterService(s string) string { return "{{|App|}}" + s + "{{[-]}}" }
func filterFlag(s string) string    { return "{{|UsageCommand|}}" + s + "{{[-]}}" }

// filterWord is one parsed word.
type filterWord struct {
	key    string
	op     byte // 0 (keep only), '+' or '-'
	values []string
}

// parseFilterWord parses one word; a plain app name is a bare service: word.
func parseFilterWord(word string) (filterWord, error) {
	w := filterWord{key: "service"}
	value := word
	if i := strings.IndexAny(word, ":="); i >= 0 {
		w.key, value = strings.ToLower(word[:i]), word[i+1:]
		if !slices.Contains(filterKeys, w.key) {
			return w, logger.Errorf("%s: unknown filter %s; the filter that works is %s", filterTyped(word), filterTyped(w.key), filterTyped("service"))
		}
	}
	if value != "" && (value[0] == '+' || value[0] == '-') {
		w.op = value[0]
	}
	for item := range strings.SplitSeq(value, ",") {
		if item != "" && (item[0] == '+' || item[0] == '-') {
			if item[0] != w.op {
				return w, logger.Errorf("%s mixes adding and removing; split it into one word for each", filterTyped(word))
			}
			item = item[1:]
		}
		switch {
		case item == "":
			return w, logger.Errorf("%s has an empty name", filterTyped(word))
		case isKeyWord(item):
			return w, logger.Errorf("%s: %s looks like another filter; separate filters with a space", filterTyped(word), filterTyped(item))
		}
		w.values = append(w.values, item)
	}
	return w, nil
}

// addsNothing is the error for a "+" (text) that would add to every service and so
// change nothing; it was almost certainly meant to keep only names, written as only.
func addsNothing(text, only string, names []string) error {
	return logger.Errorf("%s adds to every service, so it changes nothing; to act on %s only, write %s",
		filterTyped(text), filterServiceList(names), filterTyped(only))
}

// resolveServiceFilter applies words, groups and their words in order, to services: every
// service in the project except profiled ones, the services with a Compose profile,
// which DS2 never runs. It fails on a malformed word, a name no service has, a profiled
// service, a "+" or "-" with no filter after it, a "+" that adds to every service, or a
// result with no services, which would otherwise reach compose as "every service".
func resolveServiceFilter(words, services, profiled []string) (filterResult, error) {
	all := slices.Sorted(slices.Values(services))
	byLower := make(map[string]string, len(all))
	for _, s := range all {
		byLower[strings.ToLower(s)] = s
	}
	profiledLower := map[string]bool{}
	for _, s := range profiled {
		profiledLower[strings.ToLower(s)] = true
	}
	res := filterResult{Removed: map[string]string{}}

	// evalGroup applies one group's words to every service, and returns what's left and
	// the word or words that removed the last service, if any did. The bare words go
	// first: those with the same key are one list (a service has one name, so "and"
	// between them would always be empty), each key's list narrowing the set; then the
	// "+" and "-" words, in order.
	evalGroup := func(ws []string) (map[string]bool, string, error) {
		type keyList struct {
			words   []string
			matched map[string]bool
		}
		type opWord struct {
			word    string
			w       filterWord
			matched map[string]bool
		}
		var lists []*keyList
		byKey := map[string]*keyList{}
		var ops []opWord
		for _, word := range ws {
			w, err := parseFilterWord(word)
			if err != nil {
				return nil, "", err
			}
			matched := map[string]bool{}
			for _, v := range w.values {
				name, ok := byLower[strings.ToLower(v)]
				switch {
				case !ok && profiledLower[strings.ToLower(v)]:
					return nil, "", logger.Errorf("%s: %s has a Compose profile, and {{|ApplicationName|}}%s{{[-]}} doesn't run profiled services", filterTyped(word), filterService(v), version.ApplicationName)
				case !ok:
					return nil, "", logger.Errorf("%s: there's no service named %s", filterTyped(word), filterTyped(v))
				}
				matched[name] = true
			}
			if w.op != 0 {
				ops = append(ops, opWord{word, w, matched})
				continue
			}
			l := byKey[w.key]
			if l == nil {
				l = &keyList{matched: map[string]bool{}}
				byKey[w.key] = l
				lists = append(lists, l)
			}
			l.words = append(l.words, word)
			maps.Copy(l.matched, matched)
		}

		current := map[string]bool{}
		for _, s := range all {
			current[s] = true
		}
		emptiedBy := ""
		for _, l := range lists {
			hadServices := len(current) > 0
			for _, s := range all {
				if !l.matched[s] {
					delete(current, s)
				}
			}
			if hadServices && len(current) == 0 {
				emptiedBy = strings.Join(l.words, " ")
			}
		}
		for _, o := range ops {
			if o.w.op == '+' && len(current) == len(all) {
				only := strings.Join(o.w.values, ",")
				if len(o.w.values) > 1 {
					only = "service:" + only
				}
				return nil, "", addsNothing(o.word, only, o.w.values)
			}
			hadServices := len(current) > 0
			for s := range o.matched {
				if o.w.op == '+' {
					current[s] = true
				} else {
					delete(current, s)
					res.Removed[s] = o.word // protected, even if already left out
				}
			}
			if hadServices && len(current) == 0 {
				emptiedBy = o.word
			}
		}
		return current, emptiedBy, nil
	}

	// The groups: the first, with no operator (empty when the words start with one), and
	// one for each "+" or "-" with the words after it.
	type group struct {
		op    string
		words []string
	}
	groups := []group{{}}
	for i, word := range words {
		if isSetOperator(word) {
			if i == len(words)-1 || isSetOperator(words[i+1]) {
				return res, logger.Errorf("%s needs a filter after it", filterTyped(word))
			}
			groups = append(groups, group{op: word})
			continue
		}
		groups[len(groups)-1].words = append(groups[len(groups)-1].words, word)
	}

	result, emptiedBy, err := evalGroup(groups[0].words)
	if err != nil {
		return res, err
	}
	for _, gr := range groups[1:] {
		text := gr.op + " " + strings.Join(gr.words, " ")
		if gr.op == "+" && len(result) == len(all) {
			return res, addsNothing(text, strings.Join(gr.words, " "), gr.words)
		}
		matched, _, err := evalGroup(gr.words)
		if err != nil {
			return res, err
		}
		hadServices := len(result) > 0
		for s := range matched {
			switch gr.op {
			case "+":
				result[s] = true
			case "-":
				delete(result, s)
				res.Removed[s] = text // protected, even if already left out
			}
		}
		if hadServices && len(result) == 0 {
			emptiedBy = text
		}
	}
	for _, s := range all {
		if result[s] {
			res.Names = append(res.Names, s)
			delete(res.Removed, s)
		}
	}
	if len(res.Names) == 0 {
		if emptiedBy == "" {
			return res, errors.New("the filter leaves no services")
		}
		return res, logger.Errorf("the filter leaves no services (%s removed the last of them)", filterTyped(emptiedBy))
	}
	return res, nil
}

// applyServiceFilter resolves words against the services the next merge will produce
// and returns the services left, after showing the filter and what it resolved to.
// It logs the error and returns it marked as logged when the filter doesn't resolve, or when command
// would bring back a service a "-" word or group removed.
func applyServiceFilter(ctx context.Context, command string, deps DepsMode, words []string) ([]string, error) {
	fail := func(err error) ([]string, error) {
		logger.Error(ctx, "Can't apply the filter: %v", err)
		return nil, logger.Reported(errors.New(semstyle.ToPlain(err.Error())))
	}
	project, err := previewDependencies(ctx)
	if err != nil {
		return fail(fmt.Errorf("can't list the services from the app templates: %w", err))
	}
	if project == nil {
		return fail(errors.New("no apps are enabled, and " + constants.ComposeOverrideFileName + " has no services"))
	}
	var services, profiled []string
	for name, svc := range project.Services {
		if len(svc.Profiles) > 0 {
			profiled = append(profiled, name)
		} else {
			services = append(services, name)
		}
	}
	res, err := resolveServiceFilter(words, services, profiled)
	if err != nil {
		return fail(err)
	}
	noun := "services"
	if len(res.Names) == 1 {
		noun = "service"
	}
	logger.Notice(ctx, "Filter {{|UserCommand|}}%s{{[-]}} → %d %s.", strings.Join(words, " "), len(res.Names), noun)
	if err := excludedBack(project, command, deps, res); err != nil {
		return fail(err)
	}
	return res.Names, nil
}

// excludedBack returns an error when command would still act on a service a "-" word
// or group removed, through the dependencies or dependents it brings with the services
// left. It names every service left that brings one back, in one sentence for each word
// and set of services.
func excludedBack(project *types.Project, command string, deps DepsMode, res filterResult) error {
	if len(res.Removed) == 0 {
		return nil
	}
	dependencies, dependents, restartOnly := extraServices(project, command, deps, res.Names)
	// closure returns name and everything it depends on, directly or through another.
	closure := func(name string) []string {
		p, err := project.WithSelectedServices([]string{name}, types.IncludeDependencies)
		if err != nil {
			return nil
		}
		return slices.Collect(maps.Keys(p.Services))
	}
	var sentences []string
	// Services one word excluded that the same services bring back share a sentence.
	type group struct {
		word string
		via  []string
		back []string
	}
	var groups []*group
	for _, back := range dependencies {
		word, ok := res.Removed[back]
		if !ok {
			continue
		}
		// The services left that depend on back, less those that only do through
		// another of them: excluding that one is enough.
		var via []string
		for _, kept := range res.Names {
			if slices.Contains(closure(kept), back) {
				via = append(via, kept)
			}
		}
		via = slices.DeleteFunc(slices.Clone(via), func(kept string) bool {
			return slices.ContainsFunc(via, func(other string) bool {
				return other != kept && slices.Contains(closure(kept), other)
			})
		})
		if len(via) == 0 {
			continue
		}
		i := slices.IndexFunc(groups, func(g *group) bool { return g.word == word && slices.Equal(g.via, via) })
		if i < 0 {
			groups = append(groups, &group{word: word, via: via})
			i = len(groups) - 1
		}
		groups[i].back = append(groups[i].back, back)
	}
	for _, g := range groups {
		verb, it := "depends", "it"
		if len(g.via) > 1 {
			verb = "depend"
		}
		if len(g.back) > 1 {
			it = "them"
		}
		sentences = append(sentences, fmt.Sprintf("%s excludes %s, but %s %s on %s: add %s, or exclude %s too",
			filterTyped(g.word), filterServiceList(g.back), filterServiceList(g.via), verb, it, filterFlag("--no-deps"), filterThem(g.via)))
	}
	for _, back := range dependents {
		word, ok := res.Removed[back]
		if !ok {
			continue
		}
		var on []string
		for _, kept := range res.Names {
			if back != kept && slices.Contains(closure(back), kept) {
				on = append(on, kept)
			}
		}
		switch {
		case len(on) == 0:
		case restartOnly:
			sentences = append(sentences, fmt.Sprintf("%s excludes %s, but it restarts with %s: add %s, or exclude %s too",
				filterTyped(word), filterService(back), filterServiceList(on), filterFlag("--no-deps"), filterThem(on)))
		default:
			sentences = append(sentences, fmt.Sprintf("%s excludes %s, but it depends on %s: drop %s, or exclude %s too",
				filterTyped(word), filterService(back), filterServiceList(on), filterFlag("-D"), filterThem(on)))
		}
	}
	if len(sentences) == 0 {
		return nil
	}
	return logger.Errorf("%s", strings.Join(sentences, "; "))
}

// filterServiceList returns names as a themed list: "a", "a and b", "a, b and c".
func filterServiceList(names []string) string {
	styled := make([]string, len(names))
	for i, n := range names {
		styled[i] = filterService(n)
	}
	if len(styled) < 2 {
		return strings.Join(styled, "")
	}
	return strings.Join(styled[:len(styled)-1], ", ") + " and " + styled[len(styled)-1]
}

// filterThem returns the service to exclude, or "them" for several.
func filterThem(names []string) string {
	if len(names) == 1 {
		return filterService(names[0])
	}
	return "them"
}
