package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/Mr-Robot-err-404/heckl/internal/store"
	"github.com/Mr-Robot-err-404/heckl/internal/tmux"
)

type tmuxPick struct {
	File string `json:"file"`
	Line int    `json:"line,omitempty"`
}

type tmuxSessionResponse struct {
	Session string   `json:"session"`
	Attach  string   `json:"attach"`
	Opened  []string `json:"opened"`
	Skipped []string `json:"skipped,omitempty"`
}

func requestHost(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.Host)
	if err != nil {
		return r.Host
	}
	return host
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (s *Server) attachCommand(r *http.Request, session string) string {
	attach := fmt.Sprintf("tmux attach -t '%s'", session)

	host := requestHost(r)
	if isLoopback(host) {
		return attach
	}
	if s.cfg.Server.RemoteHost != "" {
		host = s.cfg.Server.RemoteHost
	}
	if s.cfg.Server.RemoteUser != "" && !strings.Contains(host, "@") {
		host = s.cfg.Server.RemoteUser + "@" + host
	}
	return fmt.Sprintf("ssh -t %s %q", host, attach)
}

type tmuxLiveResponse struct {
	Session  string `json:"session"`
	Attach   string `json:"attach"`
	Windows  int    `json:"windows"`
	Worktree string `json:"worktree"`
	HeadSHA  string `json:"headSha"`
}

func (s *Server) handleGetTmuxSession(w http.ResponseWriter, r *http.Request) {
	owner, repo, number, ok := prPath(w, r)
	if !ok {
		return
	}

	row, err := s.store.GetTmuxSession(r.Context(), owner, repo, number)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if row == nil {
		jsonOK(w, nil)
		return
	}

	if !tmux.Installed() || !s.tmux.HasSession(r.Context(), row.Name) {
		if err := s.store.DeleteTmuxSession(r.Context(), owner, repo, number); err != nil {
			slog.Error("tmux: reap stale session row failed", "session", row.Name, "err", err)
		}
		slog.Info("tmux: reaped stale session row", "session", row.Name)
		jsonOK(w, nil)
		return
	}

	jsonOK(w, tmuxLiveResponse{
		Session:  row.Name,
		Attach:   s.attachCommand(r, row.Name),
		Windows:  int(row.Windows),
		Worktree: row.Worktree,
		HeadSHA:  row.HeadSha,
	})
}

type tmuxRow struct {
	Owner     string `json:"owner"`
	Repo      string `json:"repo"`
	PRNumber  int    `json:"prNumber"`
	Session   string `json:"session"`
	Attach    string `json:"attach"`
	Windows   int    `json:"windows"`
	Worktree  string `json:"worktree"`
	HeadSHA   string `json:"headSha"`
	CreatedAt string `json:"createdAt"`
	Live      bool   `json:"live"`
}

func (s *Server) handleListTmuxSessions(w http.ResponseWriter, r *http.Request) {
	rows, err := s.store.ListTmuxSessions(r.Context())
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	live := map[string]bool{}
	if tmux.Installed() {
		live = s.tmux.LiveSessions(r.Context())
	}

	out := make([]tmuxRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, tmuxRow{
			Owner:     row.Owner,
			Repo:      row.Repo,
			PRNumber:  int(row.PrNumber),
			Session:   row.Name,
			Attach:    s.attachCommand(r, row.Name),
			Windows:   int(row.Windows),
			Worktree:  row.Worktree,
			HeadSHA:   row.HeadSha,
			CreatedAt: row.CreatedAt,
			Live:      live[row.Name],
		})
	}
	jsonOK(w, out)
}

func (s *Server) handleCleanupTmuxSessions(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Sessions []struct {
			Owner    string `json:"owner"`
			Repo     string `json:"repo"`
			PRNumber int    `json:"prNumber"`
		} `json:"sessions"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		jsonError(w, "invalid body", http.StatusBadRequest)
		return
	}
	if len(body.Sessions) == 0 {
		jsonError(w, "no sessions selected", http.StatusBadRequest)
		return
	}

	refs := make([]store.TmuxRef, 0, len(body.Sessions))
	names := make([]string, 0, len(body.Sessions))
	for _, sess := range body.Sessions {
		ref := store.TmuxRef{Owner: sess.Owner, Repo: sess.Repo, PRNumber: sess.PRNumber}
		refs = append(refs, ref)

		row, err := s.store.GetTmuxSession(r.Context(), ref.Owner, ref.Repo, ref.PRNumber)
		if err != nil {
			jsonError(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if row != nil {
			names = append(names, row.Name)
		}
	}

	var killed []string
	if tmux.Installed() {
		killed = s.tmux.KillSessions(r.Context(), names)
	}
	if err := s.store.DeleteTmuxSessions(r.Context(), refs); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	go s.reapSessions(refs)

	slog.Info("tmux sessions cleaned up", "removed", len(refs), "killed", len(killed))
	jsonOK(w, struct {
		Removed int `json:"removed"`
		Killed  int `json:"killed"`
	}{Removed: len(refs), Killed: len(killed)})
}

func (s *Server) handleTmuxSession(w http.ResponseWriter, r *http.Request) {
	owner, repo, number, ok := prPath(w, r)
	if !ok {
		return
	}

	if !s.cfg.Tmux.Enabled {
		jsonError(w, "tmux sessions are disabled in the server config", http.StatusServiceUnavailable)
		return
	}
	if !tmux.Installed() {
		jsonError(w, "tmux is not installed on the server", http.StatusServiceUnavailable)
		return
	}

	var body struct {
		Picks     []tmuxPick `json:"files"`
		SkipSetup bool       `json:"skipSetup"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		jsonError(w, "invalid body", http.StatusBadRequest)
		return
	}
	if len(body.Picks) == 0 {
		jsonError(w, "no files selected", http.StatusBadRequest)
		return
	}
	if len(body.Picks) > s.cfg.Tmux.MaxWindows {
		jsonError(w, fmt.Sprintf("too many files - %d max", s.cfg.Tmux.MaxWindows), http.StatusBadRequest)
		return
	}

	setup, err := s.store.RepoSetup(r.Context(), owner, repo)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if !body.SkipSetup && strings.TrimSpace(setup.SetupCommand) != "" {
		name := tmux.SessionName(fmt.Sprintf("%s/%s/%d", owner, repo, number))
		workflow := s.startTmuxWorkflow(owner, repo, number, body.Picks, s.attachCommand(r, name), setup.SetupCommand)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		jsonOK(w, map[string]any{"workflow": workflow.snapshot()})
		return
	}
	if !s.clearTmuxWorkflow(owner, repo, number) {
		jsonError(w, "repo setup is still running; wait for it to finish before creating a raw session", http.StatusConflict)
		return
	}
	result, err := s.createTmuxSession(r.Context(), owner, repo, number, body.Picks, "", nil)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	result.Attach = s.attachCommand(r, result.Session)
	jsonOK(w, result)
}

func (s *Server) createTmuxSession(ctx context.Context, owner, repo string, number int, picks []tmuxPick, setupCommand string, workflow *tmuxWorkflow) (*tmuxSessionResponse, error) {
	stage := func(name string) {
		if workflow != nil {
			workflow.stage(name)
		}
	}
	stage("fetch")
	pr, err := s.gh.GetPR(ctx, owner, repo, number)
	if err != nil {
		return nil, err
	}

	stage("checkout")
	worktree, err := s.checkout.Worktree(ctx, owner, repo, number, pr.HeadSHA())
	if err != nil {
		slog.Error("tmux: checkout failed", "owner", owner, "repo", repo, "pr", number, "err", err)
		return nil, err
	}

	var windows []tmux.Window
	var opened, skipped []string
	for _, p := range picks {
		path := filepath.Clean(strings.TrimPrefix(p.File, "/"))
		if path == "." || strings.HasPrefix(path, "..") {
			skipped = append(skipped, p.File)
			continue
		}
		if _, err := os.Stat(filepath.Join(worktree, path)); err != nil {
			skipped = append(skipped, p.File)
			continue
		}
		windows = append(windows, tmux.EditorWindow(s.cfg.Tmux.Editor, path, p.Line))
		opened = append(opened, path)
	}
	if len(windows) == 0 {
		return nil, fmt.Errorf("none of the selected files exist at this commit")
	}
	stage("setup")
	var output func(string)
	if workflow != nil {
		output = workflow.output
	}
	if err := s.tmux.Prepare(ctx, worktree, setupCommand, output); err != nil {
		slog.Error("tmux: editor preparation failed", "owner", owner, "repo", repo, "err", err)
		return nil, err
	}

	stage("tmux")
	name := tmux.SessionName(fmt.Sprintf("%s/%s/%d", owner, repo, number))
	if s.tmux.HasSession(ctx, name) {
		if err := s.tmux.KillSession(ctx, name); err != nil {
			return nil, err
		}
	}
	if err := s.tmux.CreateSession(ctx, name, worktree, windows); err != nil {
		slog.Error("tmux: create session failed", "session", name, "err", err)
		return nil, err
	}

	if err := s.store.SaveTmuxSession(ctx, store.NewTmuxSession{
		Owner:    owner,
		Repo:     repo,
		PRNumber: number,
		Name:     name,
		Worktree: worktree,
		HeadSHA:  pr.HeadSHA(),
		Windows:  len(windows),
	}); err != nil {
		slog.Error("tmux: persist session failed", "session", name, "err", err)
	}

	slog.Info("tmux session created", "session", name, "windows", len(windows), "skipped", len(skipped))
	return &tmuxSessionResponse{
		Session: name,
		Opened:  opened,
		Skipped: skipped,
	}, nil
}
