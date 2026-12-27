package system

import (
	"context"
	"fmt"
	"os/user"
	"runtime"
	"slices"

	"DockSTARTer2/internal/console"
	dsexec "DockSTARTer2/internal/exec"
	"DockSTARTer2/internal/logger"
)

// OfferDockerGroupFix explains that the user isn't in the "docker" group, if that's why
// Docker refuses access, and offers to add them. It reports whether it said anything; if
// not, the caller warns in general.
//
// A new group only counts from the next login on, which the user is told.
func OfferDockerGroupFix(ctx context.Context) bool {
	if runtime.GOOS == "windows" {
		return false
	}
	u, err := user.Current()
	if err != nil {
		return false
	}
	g, err := user.LookupGroup("docker")
	if err != nil {
		// No docker group on this system -- a different problem than
		// missing membership; let the generic message handle it.
		return false
	}
	ids, err := u.GroupIds()
	if err != nil {
		return false
	}
	if slices.Contains(ids, g.Gid) {
		// Already a member; the permission problem is something else.
		return false
	}

	logger.Warn(ctx, "Permission denied connecting to the Docker daemon socket: user '{{|User|}}%s{{[-]}}' is not in the '{{|User|}}docker{{[-]}}' group.", u.Username)
	yes, err := console.QuestionPrompt(ctx, logger.Notice, "Docker Group", fmt.Sprintf("Add user '%s' to the 'docker' group now?", u.Username), "Y", false)
	if err != nil || !yes {
		logger.Notice(ctx, "Not modifying group membership. To fix manually, run '{{|UserCommand|}}%s{{[-]}}' and then log out and back in.", addToGroupCommand(u.Username))
		return true
	}

	if err := addUserToDockerGroup(ctx, u.Username); err != nil {
		logger.Warn(ctx, "Failed to add user to the docker group: %v", err)
		return true
	}
	logger.Notice(ctx, "Added '{{|User|}}%s{{[-]}}' to the '{{|User|}}docker{{[-]}}' group. Log out and back in (or reboot) for it to take effect.", u.Username)
	return true
}

// addToGroupCommand returns the OS-appropriate command line for adding
// userName to the docker group, for display in messages.
func addToGroupCommand(userName string) string {
	if runtime.GOOS == "darwin" {
		return "sudo dseditgroup -o edit -a " + userName + " -t user docker"
	}
	return "sudo usermod -aG docker " + userName
}

// addUserToDockerGroup runs the OS-appropriate group-membership command via
// sudo, mirroring DS1's add_user_to_group (usermod on Linux, dseditgroup on
// macOS).
func addUserToDockerGroup(ctx context.Context, userName string) error {
	var cmdName string
	var args []string
	if runtime.GOOS == "darwin" {
		cmdName = "dseditgroup"
		args = []string{"-o", "edit", "-a", userName, "-t", "user", "docker"}
	} else {
		cmdName = "usermod"
		args = []string{"-aG", "docker", userName}
	}
	return dsexec.Sudo(ctx, cmdName, args...)
}
