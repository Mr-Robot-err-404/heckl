package server

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/Mr-Robot-err-404/heckl/internal/checkout"
	"github.com/Mr-Robot-err-404/heckl/internal/github"
	"github.com/Mr-Robot-err-404/heckl/internal/orchestrator"
	"github.com/Mr-Robot-err-404/heckl/internal/store"
	"github.com/Mr-Robot-err-404/heckl/internal/tmux"
)

const reapTimeout = 2 * time.Minute

func (s *Server) pinnedPRs(ctx context.Context) map[string]bool {
	pinned := map[string]bool{}
	s.workflowMu.Lock()
	for key, flow := range s.workflows {
		if flow.snapshot().Status == "running" {
			pinned[key] = true
		}
	}
	s.workflowMu.Unlock()

	for _, review := range s.orchestrator.Active() {
		pinned[orchestrator.PRKey(review.Owner, review.Repo, review.PRNumber)] = true
	}

	rows, err := s.store.ListTmuxSessions(ctx)
	if err != nil {
		slog.Error("reap: list tmux sessions failed", "err", err)
		return pinned
	}
	if len(rows) == 0 || !tmux.Installed() {
		return pinned
	}

	live := s.tmux.LiveSessions(ctx)
	for _, row := range rows {
		if live[row.Name] {
			pinned[orchestrator.PRKey(row.Owner, row.Repo, int(row.PrNumber))] = true
		}
	}
	return pinned
}

func (s *Server) sessionAlive(ctx context.Context, ref store.TmuxRef) bool {
	if !tmux.Installed() {
		return false
	}
	name := tmux.SessionName(fmt.Sprintf("%s/%s/%d", ref.Owner, ref.Repo, ref.PRNumber))
	return s.tmux.HasSession(ctx, name)
}

func (s *Server) reviewing(owner, repo string, prNumber int) bool {
	if s.tmuxWorkflowRunning(owner, repo, prNumber) {
		return true
	}
	key := orchestrator.PRKey(owner, repo, prNumber)
	for _, review := range s.orchestrator.Active() {
		if orchestrator.PRKey(review.Owner, review.Repo, review.PRNumber) == key {
			return true
		}
	}
	return false
}

func (s *Server) removeWorktrees(ctx context.Context, owner, repo string, trees []checkout.Worktree) int {
	removed := 0
	for _, tree := range trees {
		if s.reviewing(owner, repo, tree.PRNumber) {
			slog.Debug("reap: review started mid-sweep", "worktree", tree.Path)
			continue
		}
		if err := s.checkout.Remove(ctx, owner, repo, tree.Path); err != nil {
			slog.Error("reap: remove worktree failed", "worktree", tree.Path, "err", err)
			continue
		}
		slog.Info("reap: removed worktree", "worktree", tree.Path)
		removed++
	}
	return removed
}

// sweepRepo also reaps worktrees left behind by a force-push.
func (s *Server) sweepRepo(ctx context.Context, owner, repo string, pinned map[string]bool) (int, error) {
	trees, err := s.checkout.Worktrees(owner, repo)
	if err != nil {
		return 0, err
	}
	if len(trees) == 0 {
		return 0, nil
	}

	prs, err := s.gh.ListRepoPRs(ctx, owner, repo)
	if err != nil {
		return 0, err
	}
	if len(prs) >= github.PRPageSize {
		slog.Warn("reap: skipped, open pr list may be truncated", "owner", owner, "repo", repo)
		return 0, nil
	}

	head := make(map[int]string, len(prs))
	for _, pr := range prs {
		head[pr.Number] = checkout.SHALabel(pr.HeadSHA())
	}

	var stale []checkout.Worktree
	for _, tree := range trees {
		if pinned[orchestrator.PRKey(owner, repo, tree.PRNumber)] {
			continue
		}
		current, open := head[tree.PRNumber]
		if open && current == tree.SHA {
			continue
		}
		stale = append(stale, tree)
	}
	return s.removeWorktrees(ctx, owner, repo, stale), nil
}

// reapClosed requires open to be the complete set of open PR numbers.
func (s *Server) reapClosed(owner, repo string, open map[int]bool) {
	ctx, cancel := context.WithTimeout(context.Background(), reapTimeout)
	defer cancel()

	trees, err := s.checkout.Worktrees(owner, repo)
	if err != nil {
		slog.Error("reap: list worktrees failed", "owner", owner, "repo", repo, "err", err)
		return
	}
	if len(trees) == 0 {
		return
	}

	pinned := s.pinnedPRs(ctx)
	var stale []checkout.Worktree
	for _, tree := range trees {
		if open[tree.PRNumber] {
			continue
		}
		if pinned[orchestrator.PRKey(owner, repo, tree.PRNumber)] {
			slog.Debug("reap: worktree pinned", "worktree", tree.Path)
			continue
		}
		stale = append(stale, tree)
	}
	if len(stale) == 0 {
		return
	}

	start := time.Now()
	removed := s.removeWorktrees(ctx, owner, repo, stale)
	slog.Info("reap: closed prs swept",
		"owner", owner, "repo", repo,
		"removed", removed, "duration_ms", time.Since(start).Milliseconds())
}

func (s *Server) reapSessions(refs []store.TmuxRef) {
	ctx, cancel := context.WithTimeout(context.Background(), reapTimeout)
	defer cancel()

	pinned := s.pinnedPRs(ctx)
	removed := 0
	for _, ref := range refs {
		if pinned[orchestrator.PRKey(ref.Owner, ref.Repo, ref.PRNumber)] || s.sessionAlive(ctx, ref) {
			slog.Debug("reap: pr pinned", "owner", ref.Owner, "repo", ref.Repo, "pr", ref.PRNumber)
			continue
		}

		trees, err := s.checkout.Worktrees(ref.Owner, ref.Repo)
		if err != nil {
			slog.Error("reap: list worktrees failed", "owner", ref.Owner, "repo", ref.Repo, "err", err)
			continue
		}

		var dirs []checkout.Worktree
		for _, tree := range trees {
			if tree.PRNumber == ref.PRNumber {
				dirs = append(dirs, tree)
			}
		}
		removed += s.removeWorktrees(ctx, ref.Owner, ref.Repo, dirs)
	}
	slog.Info("reap: killed sessions swept", "removed", removed)
}
