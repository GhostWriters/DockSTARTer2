package appenv

import (
	"context"
	"net"
	"testing"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/paths"
)

// TestIPVars checks what the variables with the address of a port get by their names: a
// blank default, help and values to choose from.
func TestIPVars(t *testing.T) {
	tempDir := t.TempDir()
	origState, origTemplates := paths.StateHomeOverride, paths.TemplatesDirOverride
	paths.StateHomeOverride, paths.TemplatesDirOverride = tempDir, tempDir
	defer func() {
		paths.StateHomeOverride, paths.TemplatesDirOverride = origState, origTemplates
	}()

	for _, tt := range []struct {
		name, app string
		isIP      bool
	}{
		{"NONEXISTENTAPP__IP_8080", "NONEXISTENTAPP", true},
		{"NONEXISTENTAPP__4K__IP_8080", "NONEXISTENTAPP__4K", true},
		{"NONEXISTENTAPP___DB__IP_5432", "NONEXISTENTAPP", true},
		{"NONEXISTENTAPP__IP_WEB_ADDRESS", "NONEXISTENTAPP", true},
		{"NONEXISTENTAPP__IP", "NONEXISTENTAPP", false},
		{"NONEXISTENTAPP__IP_", "NONEXISTENTAPP", false},
		{"NONEXISTENTAPP__SHIP_80", "NONEXISTENTAPP", false},
		{"NONEXISTENTAPP__PORT_8080", "NONEXISTENTAPP", false},
	} {
		if got := VarNameToAppName(tt.name); got != tt.app {
			t.Errorf("VarNameToAppName(%q) = %q; want %q", tt.name, got, tt.app)
		}
		help, _ := lookupVarHelp(tt.name)
		if got := help == mustIPHelp(t); got != tt.isIP {
			t.Errorf("%s has the help of an address: %v; want %v", tt.name, got, tt.isIP)
		}
		def := VarDefaultValue(context.Background(), tt.name, config.AppConfig{})
		values := map[string]string{}
		for _, o := range GetVarOptions(tt.name, tt.app, def, nil) {
			values[o.Display] = o.Value
		}
		if !tt.isIP {
			if _, ok := values["This Computer Only"]; ok {
				t.Errorf("%s offers addresses", tt.name)
			}
			continue
		}
		if def != "''" {
			t.Errorf("default of %s = %s; want ''", tt.name, def)
		}
		if values["All Addresses"] != "''" || values["This Computer Only"] != "'127.0.0.1'" {
			t.Errorf("%s offers %v", tt.name, values)
		}
	}
}

func mustIPHelp(t *testing.T) varHelpEntry {
	t.Helper()
	help, ok := lookupVarHelp("NONEXISTENTAPP__IP_1")
	if !ok || help.helpLine == "" || help.helpText == "" {
		t.Fatal("no help for the address of a port")
	}
	return help
}

// TestDetectLANAddress checks that the address is in the network that's detected.
func TestDetectLANAddress(t *testing.T) {
	address := DetectLANAddress()
	if address == "" {
		t.Skip("no network")
	}
	_, network, err := net.ParseCIDR(DetectLANNetwork())
	if err != nil {
		t.Fatal(err)
	}
	if ip := net.ParseIP(address); ip == nil || !network.Contains(ip) {
		t.Errorf("DetectLANAddress() = %q, which isn't in %s", address, network)
	}
}
