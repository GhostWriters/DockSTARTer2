package config

import (
	"os"
	"strings"
	"testing"
)

func TestValidFrameAncestor(t *testing.T) {
	for site, ok := range map[string]bool{
		"https://organizr.example.com":   true,
		"https://*.example.net":          true,
		"https://dash.example.com:8443":  true,
		"":                               false,
		"   ":                            false,
		"https://a.com,https://b.com":    false,
		"https://a.com https://b.com":    false,
		"https://a.com; script-src *":    false,
		" https://organizr.example.com":  false,
		"https://organizr.example.com\n": false,
	} {
		if err := ValidFrameAncestor(site); (err == nil) != ok {
			t.Errorf("ValidFrameAncestor(%q) error = %v; want ok = %v", site, err, ok)
		}
	}
}

func TestValidAllowedHost(t *testing.T) {
	for _, host := range []string{"ds2.example.com", "testhost", "*", "192.168.1.5", "my_host.lan", "testhost.lan."} {
		if err := ValidAllowedHost(host); err != nil {
			t.Errorf("%q: %v", host, err)
		}
	}
	for _, host := range []string{"", " ", "a.com b.com", "a.com,b.com", "https://ds2.example.com",
		"https:foo", "user@host", "host?x", "host:40080", "-host", "host-", "a..b", ".host", "*.example.com"} {
		if ValidAllowedHost(host) == nil {
			t.Errorf("%q was accepted", host)
		}
	}
}

func TestServerConfigCheck(t *testing.T) {
	password := AuthConfig{Mode: "password", Password: "hash"}
	keys := AuthConfig{Mode: "pubkey", AuthKeysFile: "keys"}
	for _, tt := range []struct {
		name   string
		config ServerConfig
		want   string // in the error; "" for none
	}{
		{"both servers", ServerConfig{SSH: SSHConfig{40022}, Web: WebConfig{Port: 40080}}, ""},
		{"with a password", ServerConfig{SSH: SSHConfig{40022}, Web: WebConfig{Port: 40080, TLS: "none"}, Auth: password}, ""},
		{"SSH with keys", ServerConfig{SSH: SSHConfig{40022}, Auth: keys}, ""},
		{"no port", ServerConfig{}, "neither"},
		{"one port for both", ServerConfig{SSH: SSHConfig{80}, Web: WebConfig{Port: 80}}, "both 80"},
		{"no password", ServerConfig{SSH: SSHConfig{40022}, Auth: AuthConfig{Mode: "password"}}, "server.auth.password"},
		{"no key file", ServerConfig{SSH: SSHConfig{40022}, Auth: AuthConfig{Mode: "pubkey"}}, "auth_keys_file"},
		{"web with keys", ServerConfig{SSH: SSHConfig{40022}, Web: WebConfig{Port: 40080}, Auth: keys}, "server.web.port must be 0"},
		{"a mode there isn't", ServerConfig{SSH: SSHConfig{40022}, Auth: AuthConfig{Mode: "x"}}, `"x"`},
		{"no certificate", ServerConfig{Web: WebConfig{Port: 40080, TLS: "cert", TLSCert: "c"}}, "tls_key"},
		{"a tls there isn't", ServerConfig{Web: WebConfig{Port: 40080, TLS: "x"}}, `"x"`},
		{"a bad site", ServerConfig{Web: WebConfig{Port: 40080, FrameAncestors: []string{"a b"}}}, "frame_ancestors"},
		{"a bad host", ServerConfig{Web: WebConfig{Port: 40080, AllowedHosts: []string{"a:1"}}}, "allowed_hosts"},
		{"a bad host without a web server", ServerConfig{SSH: SSHConfig{40022}, Web: WebConfig{AllowedHosts: []string{"a:1"}}}, ""},
	} {
		err := tt.config.Check()
		if tt.want == "" && err != nil || tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)) {
			t.Errorf("%s: %v, want %q", tt.name, err, tt.want)
		}
	}
}

// TestServerPaths checks that the files of the server settings can be given as in [paths].
func TestServerPaths(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip(err)
	}
	c := ServerConfig{HostKey: "${HOME}/key", Web: WebConfig{TLSCert: "~/cert.pem", TLSKey: "${HOME}/cert.key"}, Auth: AuthConfig{AuthKeysFile: "~/keys"}}
	cert, certKey := c.Web.CertPaths()
	for got, want := range map[string]string{
		c.HostKeyPath(): "/key", cert: "/cert.pem", certKey: "/cert.key", c.Auth.KeysPath(): "/keys",
	} {
		if got != home+want {
			t.Errorf("%q, want %q", got, home+want)
		}
	}
	if path := (AuthConfig{}).KeysPath(); path != "" {
		t.Errorf("%q without a file", path)
	}
}
