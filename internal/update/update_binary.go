//go:build !windows

package update

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	dsexec "DockSTARTer2/internal/exec"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/paths"
	"DockSTARTer2/internal/sessionlocks"
	"DockSTARTer2/internal/system"
	"DockSTARTer2/internal/version"
)

// SelfUpdate replaces the program with the version that spec stands for (see
// findVersion), once the user agrees or yes is set, then restarts it with restArgs.
// force applies the version in use again.
func SelfUpdate(ctx context.Context, force, yes bool, spec string, restArgs []string) error {
	repoSlug, wanted, target, err := findVersion(ctx, spec)
	if err != nil {
		return err
	}
	if target == "" {
		warnNoChannel(ctx, wanted, repoSlug)
		return nil
	}

	from, to := AppVersionLink(version.Version), AppVersionLinkForRepo(target, repoSlug)
	question := fmt.Sprintf("Would you like to update {{|ApplicationName|}}%s{{[-]}} from '%s' to '%s' now?", version.ApplicationName, from, to)
	notice := fmt.Sprintf("Updating {{|ApplicationName|}}%s{{[-]}} from '%s' to '%s'", version.ApplicationName, from, to)
	if version.Compare(version.Version, target) == 0 && strings.EqualFold(repoSlug, sourceRepo()) {
		logger.Notice(ctx, "{{|ApplicationName|}}%s{{[-]}} is already up to date on channel '%s'.", version.ApplicationName, AppBranchLinkForRepo(channelOf(target), repoSlug))
		if wanted != version.Version {
			logger.Notice(ctx, "Current version is '%s'.", from)
		}
		if !force {
			return nil
		}
		question = fmt.Sprintf("Would you like to forcefully re-apply {{|ApplicationName|}}%s{{[-]}} update '%s'?", version.ApplicationName, from)
		notice = fmt.Sprintf("Forcefully re-applying {{|ApplicationName|}}%s{{[-]}} update '%s'", version.ApplicationName, to)
	}
	answer, err := console.QuestionPrompt(ctx, logger.Notice, "Update", question, "Y", yes)
	if err != nil {
		return err
	}
	if !answer {
		logger.Notice(ctx, "{{|ApplicationName|}}%s{{[-]}} will not be updated.", version.ApplicationName)
		return nil
	}

	logger.Notice(ctx, notice)
	exe := sessionlocks.ResolvedExePath()
	if err := installUpdate(ctx, exe, archiveURL(target, repoSlug)); err != nil {
		return err
	}
	logger.Notice(ctx, "Updated {{|ApplicationName|}}%s{{[-]}} to '%s'", version.ApplicationName, to)
	logger.Info(ctx, "Application location is '%s'.", console.FormatFilePath(exe))

	system.SetPermissions(ctx, paths.GetTimestampsDir())
	_ = paths.ResetNeeds()
	restoreCapabilities(ctx)

	// Other running instances restart into the new binary once they see this, so
	// it has to be complete by now.
	if err := sessionlocks.Sessions.WriteInstalledVersion(exe, target); err != nil {
		logger.Warn(ctx, "Could not write installed version record: %v", err)
	}

	if len(restArgs) == 0 {
		restArgs = []string{"-e"}
	}
	return ReExec(ctx, exe, restArgs)
}

// restoreCapabilities grants the new binary the capabilities that auto_setcap
// keeps on it: replacing the file dropped them. While the user has never been
// asked about them, and is there to answer, it asks.
func restoreCapabilities(ctx context.Context) {
	if runtime.GOOS != "linux" {
		return
	}
	conf := config.LoadAppConfig()
	if conf.System.AutoSetcap {
		if _, err := system.EnableSetcap(ctx); err != nil {
			logger.Warn(ctx, "Failed to re-apply file capabilities after update: %v", err)
		}
		return
	}
	if conf.System.SetcapAsked || console.TUIConfirm == nil && (!console.IsTTY() || !console.IsStdoutTTY() || !console.IsStdinTTY()) {
		return
	}
	asked, enabled, _, err := system.RunSetcapCommand(ctx)
	if err != nil {
		logger.Warn(ctx, "Failed to offer file capabilities: %v", err)
	}
	if asked {
		config.SaveSetcapAnswer(ctx, enabled)
	}
}

// ReExec shuts down the menus, or the server, for main to replace this process
// with exe, run with args.
func ReExec(ctx context.Context, exe string, args []string) error {
	if exe == "" {
		return errors.New("can't restart: the path of the running program is unknown")
	}
	logger.Notice(ctx, "Restarting {{|ApplicationName|}}%s{{[-]}}", version.ApplicationName)
	logger.Notice(ctx, "Running: {{|RunningCommand|}}exec %s{{[-]}}", console.Literal(strings.Join(append([]string{exe}, args...), " ")))

	PendingReExec = append([]string{exe}, args...)
	if console.TUIShutdown != nil {
		console.TUIShutdown()
	}
	if console.DaemonShutdown != nil {
		console.DaemonShutdown()
	}
	return nil
}

// updateSpaceMargin is room kept free beyond the new binary itself when
// checking for space to stage it.
const updateSpaceMargin = 16 << 20

// archiveBinaryName is the binary's name inside a release archive
// (.goreleaser.yaml's builds.binary), whatever the running one is called.
const archiveBinaryName = "ds2"

// installUpdate replaces the program at exe, whatever its name, with the one in
// the release archive at url. The new one is written in full beside the old one,
// on the same filesystem, then renamed over it in one step, so an update that
// fails partway -- no space left, a dropped download -- leaves the working
// program as it was.
func installUpdate(ctx context.Context, exe, url string) error {
	if exe == "" {
		return errors.New("the path of the running program is unknown")
	}
	exeDir, exeName := filepath.Dir(exe), filepath.Base(exe)

	logger.Info(ctx, "Downloading update from {{|URL|}}%s{{[-]}}", url)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to download: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("failed to download '%s': %s", url, resp.Status)
	}
	gw, err := gzip.NewReader(resp.Body)
	if err != nil {
		return fmt.Errorf("failed to create gzip reader: %w", err)
	}
	defer func() { _ = gw.Close() }()
	tr := tar.NewReader(gw)
	var size int64
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return fmt.Errorf("executable not found in archive")
		}
		if err != nil {
			return fmt.Errorf("failed to read tar header: %w", err)
		}
		if filepath.Base(header.Name) == archiveBinaryName {
			size = header.Size
			break
		}
	}

	if err := checkSpace(exeDir, size); err != nil {
		return err
	}

	// Staged beside the binary when this user can write there; otherwise in
	// a temp folder, then copied beside it with sudo.
	staged, err := os.CreateTemp(exeDir, "."+exeName+".update-*")
	if err == nil {
		defer os.Remove(staged.Name())
		if err := writeStaged(staged, tr, size); err != nil {
			return err
		}
		err := os.Rename(staged.Name(), exe)
		if err == nil {
			return nil
		}
		if !os.IsPermission(err) {
			return fmt.Errorf("failed to replace '%s': %w", exe, err)
		}
		// Staged, but only root may replace the binary (e.g. a root-owned
		// binary in a sticky folder); same filesystem, so still one step.
		if err := dsexec.Sudo(ctx, "mv", staged.Name(), exe); err != nil {
			return fmt.Errorf("sudo update failed: %w", err)
		}
		restoreOwnerMode(ctx, exe)
		return nil
	}
	if !os.IsPermission(err) {
		return fmt.Errorf("failed to stage update in '%s': %w", exeDir, err)
	}

	tmpDir, err := os.MkdirTemp("", "ds2-update-*")
	if err != nil {
		return fmt.Errorf("failed to create temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)
	if err := checkSpace(tmpDir, size); err != nil {
		return err
	}
	tmpFile, err := os.Create(filepath.Join(tmpDir, exeName))
	if err != nil {
		return fmt.Errorf("failed to create temp file: %w", err)
	}
	if err := writeStaged(tmpFile, tr, size); err != nil {
		return err
	}
	stagedPath := filepath.Join(exeDir, "."+exeName+".update")
	if err := dsexec.Sudo(ctx, "cp", tmpFile.Name(), stagedPath); err != nil {
		_ = dsexec.Sudo(ctx, "rm", "-f", stagedPath)
		return fmt.Errorf("sudo update failed staging '%s': %w", stagedPath, err)
	}
	// Same filesystem, so this replaces the binary in one step.
	if err := dsexec.Sudo(ctx, "mv", stagedPath, exe); err != nil {
		_ = dsexec.Sudo(ctx, "rm", "-f", stagedPath)
		return fmt.Errorf("sudo update failed: %w", err)
	}
	restoreOwnerMode(ctx, exe)
	return nil
}

// restoreOwnerMode gives exe, replaced with sudo, its folder's owner and
// mode 0755, which the sudo copy or move can leave wrong depending on the
// OS/umask. Native (via CAP_CHOWN/CAP_FOWNER, if this process already holds
// them from an earlier auto_setcap grant) wherever possible, sudo
// chown/chmod only for whichever piece isn't -- never assumed to need sudo
// just because the replacement did.
func restoreOwnerMode(ctx context.Context, exe string) {
	dirInfo, err := os.Stat(filepath.Dir(exe))
	if err != nil {
		return
	}
	if dirStat, ok := dirInfo.Sys().(*syscall.Stat_t); ok {
		if err := system.FixOwnerMode(ctx, exe, int(dirStat.Uid), int(dirStat.Gid), 0755); err != nil {
			logger.Warn(ctx, "Failed to restore ownership/mode on '%s': %v", exe, err)
		}
	}
}

// writeStaged writes size bytes from r to f, makes it executable, and closes
// it, returning an error when the copy comes up short or any step fails, as
// when the disk fills.
func writeStaged(f *os.File, r io.Reader, size int64) error {
	n, err := io.Copy(f, r)
	if err == nil && n != size {
		err = fmt.Errorf("wrote %d of %d bytes", n, size)
	}
	if err == nil {
		err = f.Chmod(0755)
	}
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("failed to write update to '%s': %w", f.Name(), err)
	}
	return nil
}

// checkSpace returns an error when dir's filesystem hasn't room for size
// bytes plus updateSpaceMargin; nil when it can't tell.
func checkSpace(dir string, size int64) error {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return nil
	}
	free := uint64(st.Bavail) * uint64(st.Bsize)
	need := uint64(size) + updateSpaceMargin
	if free < need {
		return fmt.Errorf("not enough free space in '%s' to update: %s needed, %s free -- the current binary is unchanged", dir, formatBytes(need), formatBytes(free))
	}
	return nil
}

// formatBytes returns n in MiB, e.g. "42.0 MiB".
func formatBytes(n uint64) string {
	return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
}
