package compose

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/GhostWriters/semstyle"
	"github.com/compose-spec/compose-go/v2/types"
)

func TestResolveServiceFilter(t *testing.T) {
	services := []string{"sonarr", "sonarr__4k", "radarr", "seerr", "nzbfast"}
	for _, tc := range []struct {
		words   []string
		want    []string
		removed []string
	}{
		{[]string{"service:-sonarr"}, []string{"nzbfast", "radarr", "seerr", "sonarr__4k"}, []string{"sonarr"}},
		{[]string{"service=-sonarr"}, []string{"nzbfast", "radarr", "seerr", "sonarr__4k"}, []string{"sonarr"}},
		{[]string{"service:-sonarr,seerr"}, []string{"nzbfast", "radarr", "sonarr__4k"}, []string{"seerr", "sonarr"}},
		{[]string{"service:-sonarr,-seerr"}, []string{"nzbfast", "radarr", "sonarr__4k"}, []string{"seerr", "sonarr"}},
		{[]string{"service:radarr,seerr"}, []string{"radarr", "seerr"}, nil},
		{[]string{"SERVICE:Radarr"}, []string{"radarr"}, nil},
		// A plain name is a bare service: word.
		{[]string{"service:-sonarr", "radarr"}, []string{"radarr"}, []string{"sonarr"}},
		// Bare narrows, + adds back from every service and lifts the protection.
		{[]string{"service:radarr", "service:+sonarr"}, []string{"radarr", "sonarr"}, nil},
		{[]string{"service:-sonarr", "service:+sonarr"}, []string{"nzbfast", "radarr", "seerr", "sonarr", "sonarr__4k"}, nil},
	} {
		res, err := resolveServiceFilter(tc.words, services, nil)
		if err != nil {
			t.Errorf("%v: %v", tc.words, err)
			continue
		}
		removed := slices.Sorted(maps.Keys(res.Removed))
		if !slices.Equal(res.Names, tc.want) || !slices.Equal(removed, tc.removed) {
			t.Errorf("%v = %v removed %v, want %v removed %v", tc.words, res.Names, removed, tc.want, tc.removed)
		}
	}
}

// Groups: a lone "+" or "-" combines the groups around it, left to right; each group
// starts from every service and its words narrow it.
func TestResolveServiceFilterGroups(t *testing.T) {
	services := []string{"sonarr", "sonarr__4k", "radarr", "seerr", "nzbfast"}
	for _, tc := range []struct {
		words   []string
		want    []string
		removed []string
	}{
		// A leading "-": every service but these.
		{[]string{"-", "sonarr"}, []string{"nzbfast", "radarr", "seerr", "sonarr__4k"}, []string{"sonarr"}},
		{[]string{"-", "sonarr", "-", "radarr"}, []string{"nzbfast", "seerr", "sonarr__4k"}, []string{"radarr", "sonarr"}},
		{[]string{"-", "service:sonarr,radarr"}, []string{"nzbfast", "seerr", "sonarr__4k"}, []string{"radarr", "sonarr"}},
		// A group narrows; "+" adds the next.
		{[]string{"sonarr", "+", "radarr"}, []string{"radarr", "sonarr"}, nil},
		{[]string{"service:sonarr,sonarr__4k", "-", "sonarr__4k"}, []string{"sonarr"}, []string{"sonarr__4k"}},
		// Left to right, no precedence: (sonarr + radarr) - radarr.
		{[]string{"sonarr", "+", "radarr", "-", "radarr"}, []string{"sonarr"}, []string{"radarr"}},
		// Names in one group are a list: "- sonarr radarr" removes both.
		{[]string{"-", "sonarr", "radarr"}, []string{"nzbfast", "seerr", "sonarr__4k"}, []string{"radarr", "sonarr"}},
		{[]string{"sonarr", "radarr"}, []string{"radarr", "sonarr"}, nil},
		{[]string{"service:sonarr", "service:radarr"}, []string{"radarr", "sonarr"}, nil},
		// A "-" group protects what it names, even when the first group left it out.
		{[]string{"radarr", "-", "sonarr"}, []string{"radarr"}, []string{"sonarr"}},
		// Re-added: no longer protected.
		{[]string{"-", "sonarr", "+", "sonarr"}, []string{"nzbfast", "radarr", "seerr", "sonarr", "sonarr__4k"}, nil},
	} {
		res, err := resolveServiceFilter(tc.words, services, nil)
		if err != nil {
			t.Errorf("%v: %v", tc.words, err)
			continue
		}
		removed := slices.Sorted(maps.Keys(res.Removed))
		if !slices.Equal(res.Names, tc.want) || !slices.Equal(removed, tc.removed) {
			t.Errorf("%v = %v removed %v, want %v removed %v", tc.words, res.Names, removed, tc.want, tc.removed)
		}
	}
	// A "-" group's removal names the group, for the refusal.
	res, _ := resolveServiceFilter([]string{"-", "sonarr"}, services, nil)
	if res.Removed["sonarr"] != "- sonarr" {
		t.Errorf("removed by %q, want - sonarr", res.Removed["sonarr"])
	}
}

func TestResolveServiceFilterErrors(t *testing.T) {
	services := []string{"sonarr", "radarr", "seerr"}
	for _, tc := range []struct {
		words []string
		want  string
	}{
		{[]string{"image:sonarr"}, "unknown filter image;"},
		{[]string{"service:-sonarr,+radarr"}, "mixes adding and removing"},
		{[]string{"service:-sonarr,,radarr"}, "empty name"},
		{[]string{"service:"}, "empty name"},
		{[]string{"service:sonarr,status:running"}, "looks like another filter"},
		{[]string{"service:-sonar"}, "no service named sonar"},
		// A plain name and a "-" for it leave nothing.
		{[]string{"sonarr", "service:-sonarr"}, "service:-sonarr removed the last"},
		{[]string{"service:-sonarr,radarr,seerr"}, "service:-sonarr,radarr,seerr removed the last"},
		{[]string{"-", "service:sonarr,radarr,seerr"}, "- service:sonarr,radarr,seerr removed the last"},
		// An operator needs a filter after it.
		{[]string{"-"}, "- needs a filter after it"},
		{[]string{"sonarr", "+"}, "+ needs a filter after it"},
		{[]string{"-", "+", "sonarr"}, "- needs a filter after it"},
		// A "+" that adds to every service changes nothing.
		{[]string{"+", "sonarr"}, "+ sonarr adds to every service, so it changes nothing; to act on sonarr only, write sonarr"},
		{[]string{"service:+sonarr"}, "service:+sonarr adds to every service, so it changes nothing; to act on sonarr only, write sonarr"},
		{[]string{"service:+sonarr,radarr"}, "to act on sonarr and radarr only, write service:sonarr,radarr"},
	} {
		_, err := resolveServiceFilter(tc.words, services, nil)
		if err == nil || !strings.Contains(semstyle.ToPlain(err.Error()), tc.want) {
			t.Errorf("%v: error %v, want one containing %q", tc.words, err, tc.want)
		}
	}
}

func TestResolveServiceFilterProfiles(t *testing.T) {
	// backup has a Compose profile: it isn't in the starting set, and naming it fails.
	services, profiled := []string{"sonarr", "radarr"}, []string{"backup"}
	res, err := resolveServiceFilter([]string{"service:-sonarr"}, services, profiled)
	if err != nil || !slices.Equal(res.Names, []string{"radarr"}) {
		t.Errorf("service:-sonarr = %v, %v; want radarr only, without the profiled backup", res.Names, err)
	}
	for _, words := range [][]string{{"service:backup"}, {"service:+backup"}, {"service:-backup"}} {
		_, err := resolveServiceFilter(words, services, profiled)
		if err == nil || !strings.Contains(semstyle.ToPlain(err.Error()), "backup has a Compose profile") {
			t.Errorf("%v: error %v, want the profile one", words, err)
		}
	}
}

func TestHasFilterWords(t *testing.T) {
	if hasFilterWords([]string{"sonarr", "radarr"}) {
		t.Error("plain names are not filter words")
	}
	if !hasFilterWords([]string{"sonarr", "service:-radarr"}) || !hasFilterWords([]string{"service=radarr"}) {
		t.Error("a word with a key is a filter word")
	}
}

func TestExcludedBack(t *testing.T) {
	// seerr and notifier depend on sonarr; doplarrrs depends on seerr; sonarr
	// depends on nzbfast; worker depends on nzbfast with restart: true.
	started := types.ServiceDependency{Condition: types.ServiceConditionStarted, Required: true}
	project := &types.Project{Services: types.Services{
		"nzbfast":   {Name: "nzbfast"},
		"radarr":    {Name: "radarr"},
		"sonarr":    {Name: "sonarr", DependsOn: types.DependsOnConfig{"nzbfast": started}},
		"seerr":     {Name: "seerr", DependsOn: types.DependsOnConfig{"sonarr": started}},
		"notifier":  {Name: "notifier", DependsOn: types.DependsOnConfig{"sonarr": started}},
		"doplarrrs": {Name: "doplarrrs", DependsOn: types.DependsOnConfig{"seerr": started}},
		"worker": {Name: "worker", DependsOn: types.DependsOnConfig{
			"nzbfast": {Condition: types.ServiceConditionStarted, Restart: true, Required: true},
		}},
	}}
	services := []string{"nzbfast", "radarr", "sonarr", "seerr", "notifier", "doplarrrs", "worker"}
	for _, tc := range []struct {
		command string
		deps    DepsMode
		words   []string
		want    string // "" for no error
	}{
		// Every direct dependent left is named; doplarrrs only through seerr is not.
		{"update", DepsDefault, []string{"service:-sonarr"}, "service:-sonarr excludes sonarr, but notifier and seerr depend on it: add --no-deps, or exclude them too"},
		{"update", DepsNone, []string{"service:-sonarr"}, ""},
		// A "-" group protects as a "-" word does, and the refusal names the group.
		{"update", DepsDefault, []string{"-", "sonarr"}, "- sonarr excludes sonarr, but notifier and seerr depend on it: add --no-deps, or exclude them too"},
		{"update", DepsDefault, []string{"-", "sonarr", "seerr", "notifier", "doplarrrs"}, ""},
		// doplarrrs brings back seerr and, through it, sonarr: one sentence.
		{"update", DepsDefault, []string{"service:-sonarr,seerr,notifier"}, "service:-sonarr,seerr,notifier excludes seerr and sonarr, but doplarrrs depends on them: add --no-deps, or exclude doplarrrs too"},
		{"update", DepsDefault, []string{"service:-sonarr,seerr,notifier,doplarrrs"}, ""},
		// Brought back by different services or words: one sentence each.
		{"update", DepsDefault, []string{"service:-sonarr", "service:-nzbfast"}, "service:-nzbfast excludes nzbfast, but notifier, seerr and worker depend on it: add --no-deps, or exclude them too; service:-sonarr excludes sonarr, but notifier and seerr depend on it: add --no-deps, or exclude them too"},
		// Narrowing never protects: seerr alone brings sonarr as a dependency.
		{"update", DepsDefault, []string{"service:seerr"}, ""},
		{"stop", DepsInclude, []string{"service:-sonarr"}, "service:-sonarr excludes sonarr, but it depends on nzbfast: drop -D, or exclude nzbfast too"},
		{"stop", DepsDefault, []string{"service:-sonarr"}, ""},
		{"restart", DepsDefault, []string{"service:-worker"}, "service:-worker excludes worker, but it restarts with nzbfast: add --no-deps, or exclude nzbfast too"},
		{"restart", DepsNone, []string{"service:-worker"}, ""},
	} {
		res, err := resolveServiceFilter(tc.words, services, nil)
		if err != nil {
			t.Fatalf("%v: %v", tc.words, err)
		}
		err = excludedBack(project, tc.command, tc.deps, res)
		switch {
		case tc.want == "" && err != nil:
			t.Errorf("%s %v %v: unexpected error %v", tc.command, tc.deps, tc.words, err)
		case tc.want != "" && (err == nil || semstyle.ToPlain(err.Error()) != tc.want):
			t.Errorf("%s %v %v: error %v, want %q", tc.command, tc.deps, tc.words, err, tc.want)
		}
	}
}
