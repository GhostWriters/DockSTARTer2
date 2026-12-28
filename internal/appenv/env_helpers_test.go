package appenv

import (
	"testing"
)

func TestAppNameToBaseAppName(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"RADARR", "RADARR"},
		{"RADARR__4K", "RADARR"},
		{"SONARR__ANIME", "SONARR"},

		// Multi-service var-file markers
		{"IMMICH___POSTGRES", "IMMICH"},
		{"IMMICH__MYINSTANCE___POSTGRES", "IMMICH"},
		{"IMMICH-DATABASE", "IMMICH"},
		{"IMMICH__MYINSTANCE-DATABASE", "IMMICH"}, // base app name only -- instance and shared-file suffix both stripped
	}

	for _, test := range tests {
		result := AppNameToBaseAppName(test.input)
		if result != test.expected {
			t.Errorf("AppNameToBaseAppName(%q) = %q; want %q", test.input, result, test.expected)
		}
	}
}

func TestAppNameToServiceName(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"RADARR", ""},
		{"RADARR__4K", ""},
		{"IMMICH___POSTGRES", "POSTGRES"},
		{"IMMICH__MYINSTANCE___POSTGRES", "POSTGRES"},
		{"IMMICH-DATABASE", "DATABASE"},
	}

	for _, test := range tests {
		result := AppNameToServiceName(test.input)
		if result != test.expected {
			t.Errorf("AppNameToServiceName(%q) = %q; want %q", test.input, result, test.expected)
		}
	}
}

// TestVarNameToAppName covers the bare-app-name form -- any service/shared
// qualifier stripped. This is what callers that look up or group by the app
// itself want (template/meta lookups, nice name, referenced-apps
// detection); see TestVarNameToAppNameService for the qualifier-preserving
// form a couple of callers still need.
func TestVarNameToAppName(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		// No double underscore
		{"SONARR_CONTAINER_NAME", ""},
		{"DOCKER_VOLUME_STORAGE", ""},

		// Valid app variables
		{"SONARR__CONTAINER_NAME", "SONARR"},
		{"SONARR__4K__CONTAINER_NAME", "SONARR__4K"},
		{"SONARR__4K__CONTAINER_NAME__TEST", "SONARR__4K"},
		{"SONARR__4K__CONTAINER__NAME", "SONARR__4K"},

		// Invalid patterns
		{"SONARR_4K__CONTAINER__NAME", ""}, // Single underscore
		{"4RADARR__ANIME__VAR", ""},        // Starts with number

		// These extract successfully, but IsAppNameValid would reject them
		{"RADARR__ENABLED__FOO", "RADARR__ENABLED"},
		{"RADARR__TAG__VAR", "RADARR__TAG"},

		// Colon-format (APPNAME:VARNAME) — used for .env.app.* vars. The
		// colon prefix may itself carry a service/shared qualifier (e.g.
		// "immich-database", "immich___postgres") identifying which
		// .env.app.* file it targets -- stripped here too, same as the
		// double-underscore forms below.
		{"WATCHTOWER:WATCHTOWER_CLEANUP", "WATCHTOWER"},
		{"SONARR:PORT_8989", "SONARR"},
		{"PLEX__4K:PLEX_CLAIM", "PLEX__4K"},
		{"IMMICH-DATABASE:DB_HOSTNAME", "IMMICH"},
		{"IMMICH___POSTGRES:POSTGRES_DB", "IMMICH"},

		// Multi-service scheme: APP[__INST]___SERVICE__VAR must resolve to
		// the app itself, with the service segment stripped -- this is the
		// bug confirmed live on dstest.lan (2026-08-28): the global .env
		// tab's own "IMMICH___ML__CONTAINER_NAME"-style vars were being
		// compared unstripped against the plain "IMMICH" app name and
		// always failing validation, blocking Save.
		{"IMMICH___POSTGRES__CONTAINER_NAME", "IMMICH"},
		{"IMMICH__MYINSTANCE___POSTGRES__CONTAINER_NAME", "IMMICH__MYINSTANCE"},
		{"IMMICH__MYINSTANCE__CONTAINER_NAME", "IMMICH__MYINSTANCE"}, // no service: unaffected regression check
	}

	for _, test := range tests {
		result := VarNameToAppName(test.input)
		if result != test.expected {
			t.Errorf("VarNameToAppName(%q) = %q; want %q", test.input, result, test.expected)
		}
	}
}

// TestVarNameToAppNameService covers the qualifier-preserving form, used
// only by the couple of callers (VarDefaultValue, lookupVarHelp) that need
// to strip a full "APPNAME[__INST]___SERVICE__" prefix back off the same
// var name -- stripping the qualifier there would leave the suffix
// computation matching against too short a prefix.
func TestVarNameToAppNameService(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"SONARR__CONTAINER_NAME", "SONARR"},
		{"SONARR__4K__CONTAINER_NAME", "SONARR__4K"},
		{"PLEX__4K:PLEX_CLAIM", "PLEX__4K"},

		// Multi-service scheme: full identity including the service
		// segment, not silently dropped.
		{"IMMICH___POSTGRES__CONTAINER_NAME", "IMMICH___POSTGRES"},
		{"IMMICH__MYINSTANCE___POSTGRES__CONTAINER_NAME", "IMMICH__MYINSTANCE___POSTGRES"},
		{"IMMICH__MYINSTANCE__CONTAINER_NAME", "IMMICH__MYINSTANCE"}, // no service: unaffected regression check
	}

	for _, test := range tests {
		result := VarNameToAppNameService(test.input)
		if result != test.expected {
			t.Errorf("VarNameToAppNameService(%q) = %q; want %q", test.input, result, test.expected)
		}
	}
}

func TestAppNameToInstanceName(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"RADARR", ""},
		{"RADARR__4K", "4K"},
		{"RADARR__4K__EXTRA", "4K__EXTRA"}, // Everything after first __
		{"SONARR__ANIME", "ANIME"},

		// Multi-service var-file markers must not leak into the instance name
		{"IMMICH___POSTGRES", ""},
		{"IMMICH__MYINSTANCE___POSTGRES", "MYINSTANCE"},
		{"IMMICH-DATABASE", ""},
	}

	for _, test := range tests {
		result := AppNameToInstanceName(test.input)
		if result != test.expected {
			t.Errorf("AppNameToInstanceName(%q) = %q; want %q", test.input, result, test.expected)
		}
	}
}

func TestIsAppNameValid(t *testing.T) {
	tests := []struct {
		input    string
		expected bool
	}{
		// Valid app names (case-insensitive)
		{"SONARR", true},
		{"Sonarr", true},
		{"RADARR__4K", true},
		{"RADARR__ANIME", true},
		{"SONARR_4K", false}, // Single underscore
		{"SONARR 4K", false}, // Space
		{"4SONARR", false},   // Starts with number

		// Invalid instance names (reserved)
		{"RADARR__ENABLED", false},
		{"RADARR__TAG", false},
		{"RADARR__CONTAINER", false},
		{"RADARR__HOSTNAME", false},

		// Colon handling (Bash compatibility)
		{"SONARR:", true},
		{":SONARR", true},
	}

	for _, test := range tests {
		result := IsAppNameValid(test.input)
		if result != test.expected {
			t.Errorf("IsAppNameValid(%q) = %v; want %v", test.input, result, test.expected)
		}
	}
}

func TestInstanceNameIsValid(t *testing.T) {
	tests := []struct {
		input    string
		expected bool
	}{
		// Valid instances
		{"4K", true},
		{"ANIME", true},
		{"TEST", true},

		// Invalid instances (reserved)
		{"ENABLED", false},
		{"TAG", false},
		{"CONTAINER", false},
		{"DEVICE", false},
		{"DEVICES", false},
		{"ENVIRONMENT", false},
		{"HOSTNAME", false},
		{"IP", false},
		{"PORT", false},
		{"NETWORK", false},
		{"RESTART", false},
		{"STORAGE", false},
		{"STORAGE2", false},
		{"STORAGE3", false},
		{"STORAGE4", false},
		{"TAG", false},

		// Case insensitive
		{"enabled", false},
		{"tag", false},
	}

	for _, test := range tests {
		result := InstanceNameIsValid(test.input)
		if result != test.expected {
			t.Errorf("InstanceNameIsValid(%q) = %v; want %v", test.input, result, test.expected)
		}
	}
}

func TestIsGlobalVar(t *testing.T) {
	tests := []struct {
		input    string
		expected bool
	}{
		// Global variables (no __ or only one segment)
		{"PUID", true},
		{"PGID", true},
		{"TZ", true},
		{"DOCKER_VOLUME_STORAGE", true},
		{"HOME", true},

		// App variables (have __ with segments)
		{"RADARR__ENABLED", false},
		{"RADARR__PORT_7878", false},
		{"RADARR__4K__ENABLED", false},
		{"SONARR__CONTAINER_NAME", false},
	}

	for _, test := range tests {
		result := IsGlobalVar(test.input)
		if result != test.expected {
			t.Errorf("IsGlobalVar(%q) = %v; want %v", test.input, result, test.expected)
		}
	}
}

func TestAppVarsLines(t *testing.T) {
	lines := []string{
		"PUID='1000'",
		"PGID='1000'",
		"TZ='UTC'",
		"RADARR__ENABLED='true'",
		"RADARR__PORT_7878='7878'",
		"RADARR__CONTAINER_NAME='radarr'",
		"RADARR__4K__ENABLED='true'",
		"RADARR__4K__PORT_7878='7879'",
		"RADARR__4K__CONTAINER_NAME='radarr__4k'",
		"SONARR__ENABLED='true'",
		"# Comment line",
		"",
	}

	globals := AppVarsLines("", lines)
	expectedGlobals := []string{
		"PUID='1000'",
		"PGID='1000'",
		"TZ='UTC'",
	}
	if len(globals) != len(expectedGlobals) {
		t.Errorf("AppVarsLines(\"\") returned %d variables, want %d", len(globals), len(expectedGlobals))
	}
	for i, expected := range expectedGlobals {
		if i >= len(globals) || globals[i] != expected {
			t.Errorf("AppVarsLines(\"\")[%d] = %q; want %q", i, globals[i], expected)
		}
	}

	radarrVars := AppVarsLines("RADARR", lines)
	expectedRadarr := []string{
		"RADARR__ENABLED='true'",
		"RADARR__PORT_7878='7878'",
		"RADARR__CONTAINER_NAME='radarr'",
	}
	if len(radarrVars) != len(expectedRadarr) {
		t.Errorf("AppVarsLines(\"RADARR\") returned %d variables, want %d", len(radarrVars), len(expectedRadarr))
		t.Logf("Got: %v", radarrVars)
	}
	for i, expected := range expectedRadarr {
		if i >= len(radarrVars) || radarrVars[i] != expected {
			t.Errorf("AppVarsLines(\"RADARR\")[%d] = %q; want %q", i, radarrVars[i], expected)
		}
	}

	radarr4kVars := AppVarsLines("RADARR__4K", lines)
	expectedRadarr4k := []string{
		"RADARR__4K__ENABLED='true'",
		"RADARR__4K__PORT_7878='7879'",
		"RADARR__4K__CONTAINER_NAME='radarr__4k'",
	}
	if len(radarr4kVars) != len(expectedRadarr4k) {
		t.Errorf("AppVarsLines(\"RADARR__4K\") returned %d variables, want %d", len(radarr4kVars), len(expectedRadarr4k))
		t.Logf("Got: %v", radarr4kVars)
	}
	for i, expected := range expectedRadarr4k {
		if i >= len(radarr4kVars) || radarr4kVars[i] != expected {
			t.Errorf("AppVarsLines(\"RADARR__4K\")[%d] = %q; want %q", i, radarr4kVars[i], expected)
		}
	}

	sonarrVars := AppVarsLines("SONARR", lines)
	if len(sonarrVars) != 1 {
		t.Errorf("AppVarsLines(\"SONARR\") returned %d variables, want 1", len(sonarrVars))
	}
}

// TestVarNameIsValid mirrors test_varname_is_valid in varname_is_valid.sh.
// VarTypes: "", _BARE_, _GLOBAL_, _APPNAME_, _APPNAME_:, <appname>:, <appname>
func TestVarNameIsValid(t *testing.T) {
	tests := []struct {
		varName  string
		varType  string
		expected bool
	}{
		// VarType="" — accepts any valid variable
		{"TZ", "", true},
		{"RADARR__TEST", "", true},
		{"RADARR_4K", "", true},
		{"RADARR__TAG", "", true},
		{"Radarr__TAG", "", true},
		{"RADARR__4K__TAG", "", true},
		{"RADARR__4K__tag", "", true},
		{"RADARR:varname", "", true}, // colon-format
		{"2TZ", "", false},
		{"2radarr:radarr", "", false},
		{"radarr:varname", "", true}, // case-insensitive appname

		// VarType="_BARE_" — any valid identifier (letters, digits, underscore)
		{"TZ", "_BARE_", true},
		{"RADARR__TEST", "_BARE_", true},
		{"RADARR_4K", "_BARE_", true},
		{"RADARR__TAG", "_BARE_", true},
		{"Radarr__TAG", "_BARE_", true},
		{"RADARR__4K__TAG", "_BARE_", true},
		{"RADARR__4K__tag", "_BARE_", true},
		{"2TZ", "_BARE_", false},
		{"2radarr:radarr", "_BARE_", false},
		{"radarr:varname", "_BARE_", false},

		// VarType="_GLOBAL_" — bare identifier that is not an app var
		{"TZ", "_GLOBAL_", true},
		{"RADARR_4K", "_GLOBAL_", true},
		{"Radarr__TAG", "_GLOBAL_", true}, // mixed case → VarNameToAppName=""
		{"RADARR__TEST", "_GLOBAL_", false},
		{"RADARR__TAG", "_GLOBAL_", false},
		{"RADARR__4K__TAG", "_GLOBAL_", false},
		{"RADARR__4K__tag", "_GLOBAL_", false},
		{"2TZ", "_GLOBAL_", false},
		{"radarr:varname", "_GLOBAL_", false},

		// VarType="_APPNAME_" — bare identifier that is an app var
		{"RADARR__TEST", "_APPNAME_", true},
		{"RADARR__TAG", "_APPNAME_", true},
		{"RADARR__4K__TAG", "_APPNAME_", true},
		{"RADARR__4K__tag", "_APPNAME_", true},
		{"TZ", "_APPNAME_", false},
		{"RADARR_4K", "_APPNAME_", false},
		{"Radarr__TAG", "_APPNAME_", false}, // VarNameToAppName=""
		{"2TZ", "_APPNAME_", false},
		{"radarr:varname", "_APPNAME_", false},

		// VarType="_APPNAME_:" — colon-format with any valid app name
		{"RADARR:varname", "_APPNAME_:", true},
		{"RADARR__4K:varname", "_APPNAME_:", true},
		{"radarr:varname", "_APPNAME_:", true}, // case-insensitive appname
		{"2radarr:radarr", "_APPNAME_:", false},
		{"RADARR:2var", "_APPNAME_:", false}, // var starts with digit
		{"TZ", "_APPNAME_:", false},
		{"RADARR__TEST", "_APPNAME_:", false},
		{"immich-database:DB_PASSWORD", "_APPNAME_:", true},               // multi-service shared/virtual file
		{"immich___postgres:POSTGRES_DB", "_APPNAME_:", true},             // multi-service per-service file
		{"immich__myinstance-database:DB_PASSWORD", "_APPNAME_:", true},   // instance + shared/virtual qualifier
		{"immich__myinstance___postgres:POSTGRES_DB", "_APPNAME_:", true}, // instance + per-service qualifier

		// VarType="radarr:" — colon-format for specific app (case-insensitive)
		{"radarr:varname", "radarr:", true},
		{"RADARR:varname", "radarr:", true},
		{"SONARR:varname", "radarr:", false},
		{"2radarr:radarr", "radarr:", false},
		{"radarr:2var", "radarr:", false},
		{"TZ", "radarr:", false},
		{"RADARR__TEST", "radarr:", false},

		// VarType="radarr" — double-underscore var for specific app (case-insensitive)
		{"RADARR__TEST", "radarr", true},
		{"RADARR__TAG", "radarr", true},
		{"RADARR__4K__TAG", "radarr", false}, // appname is RADARR__4K, not RADARR
		{"SONARR__TEST", "radarr", false},
		{"TZ", "radarr", false},
		{"radarr:varname", "radarr", false}, // Matching Bash behavior: APPNAME (no colon) requires __ prefix
		{"radarr:varname", "radarr:", true}, // Matching Bash behavior: APPNAME: (with colon) requires : separator
		{"Radarr__TAG", "radarr", false},    // VarNameToAppName=""
	}

	for _, test := range tests {
		result := VarNameIsValid(test.varName, test.varType)
		if result != test.expected {
			t.Errorf("VarNameIsValid(%q, %q) = %v; want %v", test.varName, test.varType, result, test.expected)
		}
	}
}
