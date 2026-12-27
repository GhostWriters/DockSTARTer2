package serve

import (
	"bufio"
	"context"
	"os"
	"slices"
	"strings"

	"charm.land/ssh"
	"golang.org/x/crypto/bcrypt"

	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/logger"
)

// checkPassword verifies a plaintext password against a bcrypt hash stored
// in dockstarter2.toml. Returns true if they match.
func checkPassword(plaintext, hash string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(plaintext))
	return err == nil
}

// limits are the options of an authorized_keys file that limit what a key may be used for,
// or from where or until when, in ways that this server can't see to.
var limits = []string{"cert-authority", "command", "expiry-time", "from", "no-pty", "principals", "restrict", "verify-required"}

// authorizedKeysContains reports whether key may log in by the OpenSSH authorized_keys file
// at path. Lines that aren't a key's are skipped, and so are the keys with one of limits.
func authorizedKeysContains(ctx context.Context, path string, key ssh.PublicKey) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 || line[0] == '#' {
			continue
		}
		parsed, _, options, _, err := ssh.ParseAuthorizedKey(line)
		if err != nil || !ssh.KeysEqual(parsed, key) {
			continue
		}
		limit := ""
		for _, option := range options {
			if name, _, _ := strings.Cut(strings.ToLower(option), "="); slices.Contains(limits, name) {
				limit = name
			}
		}
		if limit == "" {
			return true
		}
		logger.Warn(ctx, "A key was refused: '%s' limits its use with '%s', which this server doesn't support.", console.FormatFilePath(path), limit)
	}
	return false
}
