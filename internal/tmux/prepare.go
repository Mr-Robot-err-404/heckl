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
	"sync"
	"syscall"
	"time"
)

func (tm *Tmux) Prepare(ctx context.Context, directory, command string, stream func(string)) error {
	if strings.TrimSpace(command) == "" {
		return nil
	}
	if stream != nil {
		stream("Waiting for editor preparation.\n")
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
		if stream != nil {
			stream("Editor dependencies already prepared.\n")
		}
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	slog.Info("preparing editor dependencies", "worktree", directory)
	if stream != nil {
		stream("Running repo setup command.\n")
	}
	cmd := exec.CommandContext(ctx, "bash", "-c", command)
	cmd.Dir = directory
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 5 * time.Second
	output := &preparationOutput{stream: stream}
	cmd.Stdout = output
	cmd.Stderr = output
	err = cmd.Run()
	if err != nil {
		return fmt.Errorf("editor preparation failed: %w\n%s", err, strings.TrimSpace(output.text))
	}
	if err := os.WriteFile(marker, []byte(fingerprint), 0o600); err != nil {
		return fmt.Errorf("editor preparation: save marker: %w", err)
	}
	slog.Info("editor dependencies ready", "worktree", directory)
	return nil
}

type preparationOutput struct {
	mu     sync.Mutex
	text   string
	stream func(string)
}

func (out *preparationOutput) Write(data []byte) (int, error) {
	out.mu.Lock()
	defer out.mu.Unlock()
	out.text += string(data)
	if len(out.text) > 8000 {
		out.text = out.text[len(out.text)-8000:]
	}
	if out.stream != nil {
		out.stream(string(data))
	}
	return len(data), nil
}
