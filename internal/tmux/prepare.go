package tmux

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func (tm *Tmux) Prepare(ctx context.Context, directory, command string) error {
	if strings.TrimSpace(command) == "" {
		return nil
	}
	tm.prepareMu.Lock()
	defer tm.prepareMu.Unlock()

	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	git := exec.CommandContext(ctx, "git", "rev-parse", "--absolute-git-dir")
	git.Dir = directory
	gitDir, err := git.Output()
	if err != nil {
		return fmt.Errorf("editor preparation: locate worktree metadata: %w", err)
	}
	marker := filepath.Join(strings.TrimSpace(string(gitDir)), "heckl-editor-prepared")
	fingerprint := fmt.Sprintf("%x", sha256.Sum256([]byte(command)))
	previous, err := os.ReadFile(marker)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("editor preparation: read marker: %w", err)
	}
	if string(previous) == fingerprint {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	slog.Info("preparing editor dependencies", "worktree", directory)
	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	cmd.Dir = directory
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 5 * time.Second
	output, err := cmd.CombinedOutput()
	if err != nil {
		if len(output) > 8000 {
			output = output[len(output)-8000:]
		}
		return fmt.Errorf("editor preparation failed: %w\n%s", err, strings.TrimSpace(string(output)))
	}
	if err := os.WriteFile(marker, []byte(fingerprint), 0o600); err != nil {
		return fmt.Errorf("editor preparation: save marker: %w", err)
	}
	slog.Info("editor dependencies ready", "worktree", directory)
	return nil
}
