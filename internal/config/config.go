package config

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	toml "github.com/pelletier/go-toml/v2"

	"DockSTARTer2/internal/assets"
	"DockSTARTer2/internal/paths"
)

func defaultConfigBytes() []byte {
	b, _ := assets.GetDefaultConfig()
	return b
}

// ThemeDefaultsOverlayHook, if set, gives conf the settings its theme suggests, on a
// first run. present has the keys that a DockSTARTer config file set (see
// settingKeys), which stay as they are. The theme package sets it, as config can't
// import that.
var ThemeDefaultsOverlayHook func(conf *AppConfig, present map[string]bool)

// ServerTLSDefaultHook, if set, is called for a config file that's loaded. present has
// the keys in the file (see settingKeys): one without "server.web.tls" is from
// before there was HTTPS. The serve package sets it, as config can't import that.
var ServerTLSDefaultHook func(conf *AppConfig, present map[string]bool)

// TintRefMigrationHook, if set, returns a tint reference in its canonical form, or
// as it is (see migrateTintRefs). The commands package sets it, as config can't
// import that.
var TintRefMigrationHook func(ref string) string

// DefaultConfig returns the built-in defaults.
func DefaultConfig() AppConfig {
	conf := AppConfig{Arch: HostArch()}
	_ = toml.Unmarshal(defaultConfigBytes(), &conf)
	return conf
}

// AppConfig holds the application configuration settings.
type AppConfig struct {
	Appearance AppearanceConfig `toml:"appearance"`
	Paths      PathConfig       `toml:"paths"`
	Server     ServerConfig     `toml:"server"`
	System     SystemConfig     `toml:"system"`

	// PathsErr tells why ConfigDir and ComposeDir aren't known, nil if they are: the
	// config file can't be read, or not what it has in [paths]. Until it's mended,
	// nothing may use them, as the default folders may be someone else's.
	PathsErr error `toml:"-"`

	// These are helper fields for runtime use, not saved to TOML
	Arch       string     `toml:"-"`
	ConfigDir  string     `toml:"-"`
	ComposeDir string     `toml:"-"`
	RawPaths   PathConfig `toml:"-"` // Unexpanded values as read from TOML
}

// SystemConfig holds host-system integration settings.
type SystemConfig struct {
	// SetcapAsked records whether the one-time AutoSetcap question has
	// already been put to the user, so it's never asked twice. Setting
	// AutoSetcap true by hand works without this: an enabled AutoSetcap
	// applies regardless of whether the question was ever asked.
	SetcapAsked bool `toml:"setcap_asked"`
	// AutoSetcap enables the optional Linux capability grant
	// (CAP_CHOWN/CAP_FOWNER via "sudo setcap") that lets DS2 fix file
	// ownership/permissions without sudo. When true, the grant is
	// re-applied automatically whenever the binary lacks the capabilities
	// (e.g. after a self-update replaced it).
	AutoSetcap bool `toml:"auto_setcap"`
}

// ServerConfig holds SSH and web server settings.
// The server is active when ssh.port > 0. Set ssh.port = 0 (or omit it) to
// disable. There is no separate enabled flag — the port is the intent signal.
type ServerConfig struct {
	SSH     SSHConfig  `toml:"ssh"`
	Web     WebConfig  `toml:"web"`
	Auth    AuthConfig `toml:"auth"`
	HostKey string     `toml:"host_key"` // Path to persistent host key file
}

// Check returns why the servers can't start with these settings, or nil.
func (s ServerConfig) Check() error {
	if s.SSH.Port == 0 && s.Web.Port == 0 {
		return errors.New("neither server.ssh.port nor server.web.port is set")
	}
	if s.SSH.Port == s.Web.Port {
		return fmt.Errorf("server.ssh.port and server.web.port are both %d", s.SSH.Port)
	}
	switch s.Auth.Mode {
	case "none", "":
	case "password":
		if s.Auth.Password == "" {
			return errors.New("server.auth.password must be set when server.auth.mode is \"password\"")
		}
	case "pubkey":
		if s.Web.Port > 0 {
			// Without a login, it would let in everyone whom the SSH server doesn't.
			return errors.New("the web server can't check public keys: with server.auth.mode \"pubkey\", server.web.port must be 0")
		}
		if s.Auth.AuthKeysFile == "" {
			return errors.New("server.auth.auth_keys_file must be set when server.auth.mode is \"pubkey\"")
		}
	default:
		return fmt.Errorf("unknown server.auth.mode %q (valid: password, pubkey, none)", s.Auth.Mode)
	}
	if s.Web.Port > 0 {
		return s.Web.check()
	}
	return nil
}

// check returns why the web server can't start with these settings, or nil.
func (w WebConfig) check() error {
	switch w.TLS {
	case "self-signed", "none", "":
	case "cert":
		if w.TLSCert == "" || w.TLSKey == "" {
			return errors.New("server.web.tls_cert and server.web.tls_key must both be set when server.web.tls is \"cert\"")
		}
	default:
		return fmt.Errorf("unknown server.web.tls %q (valid: self-signed, cert, none)", w.TLS)
	}
	for _, site := range w.FrameAncestors {
		if err := ValidFrameAncestor(site); err != nil {
			return fmt.Errorf("server.web.frame_ancestors: %w", err)
		}
	}
	for _, host := range w.AllowedHosts {
		if err := ValidAllowedHost(host); err != nil {
			return fmt.Errorf("server.web.allowed_hosts: %w", err)
		}
	}
	return nil
}

// HostKeyPath returns the file of the SSH server's private key.
func (s ServerConfig) HostKeyPath() string {
	if s.HostKey != "" {
		return ExpandVariables(s.HostKey)
	}
	return filepath.Join(paths.GetStateDir(), "server_host_key")
}

// SSHConfig holds settings for the SSH server.
type SSHConfig struct {
	Port int `toml:"port"` // TCP port for the SSH server (0 = disabled)
}

// WebConfig holds settings for the optional sip-based web frontend.
type WebConfig struct {
	Port int `toml:"port"` // TCP port for the web server (0 = disabled)

	// TLS selects how the web server serves connections:
	//   "self-signed" (default, or empty) -- sip generates and manages its
	//     own self-signed certificate. Browsers show a one-time warning.
	//   "cert" -- use the certificate/key at TLSCert/TLSKey.
	//   "none" -- plain HTTP, no encryption. Anyone on the network path can
	//     read (and, with auth.mode = "password", capture) traffic.
	TLS     string `toml:"tls"`
	TLSCert string `toml:"tls_cert"` // Path to a certificate file, when tls = "cert"
	TLSKey  string `toml:"tls_key"`  // Path to the certificate's private key, when tls = "cert"

	// FrameAncestors are the sites, besides the web server's own, allowed to
	// show it in a frame (e.g. a dashboard embedding it), each a CSP
	// frame-ancestors source such as "https://organizr.example.com".
	FrameAncestors []string `toml:"frame_ancestors"`

	// AllowedHosts are host names, besides the machine's own hostname, that
	// browsers may use to reach the web server (e.g. a reverse proxy's
	// "ds2.example.com"). With tls = "none" and no password, a session whose
	// Host header names anything else is refused, guarding against DNS
	// rebinding; IP addresses, localhost and names under .localhost always
	// pass. "*" (the default) allows any name.
	AllowedHosts []string `toml:"allowed_hosts"`
}

// CertPaths returns the files of the web server's own certificate and its private key, for
// tls = "cert". One that isn't set is "".
func (w WebConfig) CertPaths() (cert, key string) {
	return ExpandVariables(w.TLSCert), ExpandVariables(w.TLSKey)
}

// allowedHostPattern is one host name as a browser's Host header carries
// it: dot-separated labels of letters, digits, '-' and '_', each starting
// and ending with a letter, digit or '_', and an optional trailing dot.
var allowedHostPattern = regexp.MustCompile(`^[A-Za-z0-9_]([A-Za-z0-9_-]*[A-Za-z0-9_])?(\.[A-Za-z0-9_]([A-Za-z0-9_-]*[A-Za-z0-9_])?)*\.?$`)

// ValidAllowedHost rejects an AllowedHosts entry that can't match a
// browser's Host header: anything but "*" or one host name, such as a URL,
// a port, or several names. IP addresses need no entry; they always pass.
func ValidAllowedHost(host string) error {
	if host != "*" && !allowedHostPattern.MatchString(host) {
		return fmt.Errorf("'%s' is not one host name; give one per entry, such as ds2.example.com, without a scheme or port", host)
	}
	return nil
}

// ValidFrameAncestor rejects a FrameAncestors entry sip would refuse at
// startup: empty, or more than one CSP source.
func ValidFrameAncestor(site string) error {
	if strings.TrimSpace(site) == "" || strings.ContainsAny(site, " \t;,\r\n") {
		return fmt.Errorf("'%s' is not one site; give one per entry, such as https://organizr.example.com", site)
	}
	return nil
}

// AuthConfig holds authentication settings for the SSH server.
type AuthConfig struct {
	// Mode: "password", "pubkey", or "none" (none prints a warning on startup)
	Mode         string `toml:"mode"`
	Password     string `toml:"password"`       // bcrypt hash of the password
	AuthKeysFile string `toml:"auth_keys_file"` // Path to authorized_keys file
}

// KeysPath returns the file with the public keys that may log in, or "" if it isn't set.
func (a AuthConfig) KeysPath() string { return ExpandVariables(a.AuthKeysFile) }

// PathConfig holds directory path settings.
type PathConfig struct {
	ConfigFolder  string `toml:"config_folder"`
	ComposeFolder string `toml:"compose_folder"`
}

// HostArch returns the host's architecture as template file names spell it:
// x86_64, aarch64, or Go's name for anything else.
func HostArch() string {
	switch runtime.GOARCH {
	case "amd64":
		return "x86_64"
	case "arm64":
		return "aarch64"
	default:
		return runtime.GOARCH
	}
}
