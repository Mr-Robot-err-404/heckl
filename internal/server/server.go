package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Mr-Robot-err-404/heckl/internal/checkout"
	"github.com/Mr-Robot-err-404/heckl/internal/config"
	"github.com/Mr-Robot-err-404/heckl/internal/github"
	"github.com/Mr-Robot-err-404/heckl/internal/opencode"
	"github.com/Mr-Robot-err-404/heckl/internal/orchestrator"
	"github.com/Mr-Robot-err-404/heckl/internal/store"
	"github.com/Mr-Robot-err-404/heckl/internal/tmux"
)

var allowedAssetProxyHosts = map[string]bool{
	"github.com":                                true,
	"user-images.githubusercontent.com":         true,
	"private-user-images.githubusercontent.com": true,
}

type Server struct {
	gh              *github.Client
	store           *store.Store
	oc              *opencode.Client
	orchestrator    *orchestrator.Orchestrator
	checkout        *checkout.Manager
	tmux            *tmux.Tmux
	cfg             *config.Config
	mux             *http.ServeMux
	workflowMu      sync.Mutex
	workflows       map[string]*tmuxWorkflow
	workflowChanged chan struct{}
	squireMu        sync.Mutex
	squires         map[string]*squireJob
}

func New(gh *github.Client, store *store.Store, oc *opencode.Client, orc *orchestrator.Orchestrator, co *checkout.Manager, cfg *config.Config) *Server {
	s := &Server{gh: gh, store: store, oc: oc, orchestrator: orc, checkout: co, tmux: tmux.Init(), cfg: cfg, mux: http.NewServeMux()}
	s.routes()
	s.workflows = make(map[string]*tmuxWorkflow)
	s.workflowChanged = make(chan struct{})
	s.squires = make(map[string]*squireJob)
	if err := s.store.InterruptSquires(context.Background()); err != nil {
		slog.Error("squire: reset interrupted requests", "err", err)
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if _, err := s.sweepOpencodeSessions(ctx, true); err != nil {
			slog.Warn("squire: startup session cleanup", "err", err)
		}
	}()
	return s
}

func (s *Server) Static(files http.FileSystem) {
	assets := http.FileServer(files)

	s.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}

		name := path.Clean("/" + r.URL.Path)
		if f, err := files.Open(name); err == nil {
			f.Close()
			assets.ServeHTTP(w, r)
			return
		}
		if path.Ext(name) != "" {
			http.NotFound(w, r)
			return
		}

		index, err := files.Open("/index.html")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer index.Close()

		info, err := index.Stat()
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		http.ServeContent(w, r, "index.html", info.ModTime(), index)
	})
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
	s.mux.ServeHTTP(sw, r)

	level := slog.LevelInfo
	switch {
	case sw.status >= 400:
		level = slog.LevelWarn
	case !strings.HasPrefix(r.URL.Path, "/api/"):
		level = slog.LevelDebug
	}

	requestPath := r.URL.Path
	if strings.HasPrefix(requestPath, "/api/squire/") {
		requestPath = "/api/squire/[redacted]"
	}
	slog.Log(r.Context(), level, "request",
		"method", r.Method,
		"path", requestPath,
		"status", sw.status,
		"duration_ms", time.Since(start).Milliseconds(),
	)
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (sw *statusWriter) WriteHeader(code int) {
	sw.status = code
	sw.ResponseWriter.WriteHeader(code)
}

func (sw *statusWriter) Unwrap() http.ResponseWriter { return sw.ResponseWriter }

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/opencode/session/{session}", s.handleOpencodeSession)
	s.mux.HandleFunc("GET /api/orgs", s.handleListOrgs)
	s.mux.HandleFunc("GET /api/repos", s.handleListRepos)
	s.mux.HandleFunc("GET /api/repo-config", s.handleRepoConfig)
	s.mux.HandleFunc("GET /api/repos/{owner}", s.handleListReposByOwner)
	s.mux.HandleFunc("POST /api/repos", s.handleAddRepo)
	s.mux.HandleFunc("DELETE /api/repos/{owner}/{name}", s.handleDeleteRepo)
	s.mux.HandleFunc("GET /api/recent-prs", s.handleListRecentPRs)
	s.mux.HandleFunc("GET /api/recent-prs/filter", s.handleGetRecentPRFilter)
	s.mux.HandleFunc("PUT /api/recent-prs/filter", s.handleSetRecentPRFilter)
	s.mux.HandleFunc("GET /api/prs/{owner}/{repo}", s.handleListPRs)
	s.mux.HandleFunc("GET /api/prs/{owner}/{repo}/{number}", s.handleGetPR)
	s.mux.HandleFunc("GET /api/prs/{owner}/{repo}/{number}/comments", s.handlePRComments)
	s.mux.HandleFunc("GET /api/prs/{owner}/{repo}/{number}/conversation", s.handleConversation)
	s.mux.HandleFunc("GET /api/diff/{owner}/{repo}/{number}", s.handleDiff)
	s.mux.HandleFunc("GET /api/blob/{owner}/{repo}/{number}", s.handleBlob)
	s.mux.HandleFunc("POST /api/prefetch/{owner}/{repo}", s.handlePrefetch)
	s.mux.HandleFunc("GET /api/asset", s.handleAsset)
	s.mux.HandleFunc("GET /api/reviews/history", s.handleReviewHistory)
	s.mux.HandleFunc("GET /api/reviews/stream", s.handleReviewsStream)
	s.mux.HandleFunc("GET /api/theme", s.handleGetTheme)
	s.mux.HandleFunc("PUT /api/theme", s.handleSetTheme)
	s.mux.HandleFunc("GET /api/agents", s.handleListAgents)
	s.mux.HandleFunc("GET /api/agents/config", s.handleAgentConfig)
	s.mux.HandleFunc("PUT /api/agents/config", s.handleSaveAgentConfig)
	s.mux.HandleFunc("POST /api/review/{owner}/{repo}/{number}", s.handleReview)
	s.mux.HandleFunc("POST /api/review/{owner}/{repo}/{number}/agent/{agent}", s.handleRerunAgent)
	s.mux.HandleFunc("DELETE /api/review/{owner}/{repo}/{number}", s.handleCancelReview)
	s.mux.HandleFunc("DELETE /api/review/{owner}/{repo}/{number}/agent/{agent}", s.handleCancelReview)
	s.mux.HandleFunc("GET /api/review/{owner}/{repo}/{number}/stream", s.handleReviewStream)
	s.mux.HandleFunc("GET /api/notifications", s.handleListNotifications)
	s.mux.HandleFunc("POST /api/notifications/read", s.handleReadNotifications)
	s.mux.HandleFunc("GET /api/tmux", s.handleListTmuxSessions)
	s.mux.HandleFunc("POST /api/repos/{owner}/{repo}/squire", s.handleStartSquire)
	s.mux.HandleFunc("DELETE /api/repos/{owner}/{repo}/squire", s.handleCancelSquire)
	s.mux.HandleFunc("POST /api/squire/{token}", s.handleSquireTool)
	s.mux.HandleFunc("POST /api/tmux/cleanup", s.handleCleanupTmuxSessions)
	s.mux.HandleFunc("GET /api/tmux/{owner}/{repo}/{number}", s.handleGetTmuxSession)
	s.mux.HandleFunc("POST /api/tmux/{owner}/{repo}/{number}", s.handleTmuxSession)
	s.mux.HandleFunc("GET /api/tmux/{owner}/{repo}/{number}/workflow", s.handleTmuxWorkflowStream)
}

type prResponse struct {
	Owner        string `json:"Owner"`
	Repo         string `json:"Repo"`
	Number       int    `json:"Number"`
	Title        string `json:"Title"`
	Body         string `json:"Body"`
	State        string `json:"State"`
	Merged       bool   `json:"Merged"`
	Author       string `json:"Author"`
	AuthorAvatar string `json:"AuthorAvatar"`
	HtmlUrl      string `json:"HtmlUrl"`
	Draft        bool   `json:"Draft"`
	CreatedAt    string `json:"CreatedAt"`
	UpdatedAt    string `json:"UpdatedAt"`

	BaseSha string `json:"baseSha,omitempty"`
	BaseRef string `json:"baseRef,omitempty"`
	HeadSha string `json:"headSha,omitempty"`
	HeadRef string `json:"headRef,omitempty"`

	RequestedReviewers []userResponse           `json:"requestedReviewers,omitempty"`
	Approvals          []userResponse           `json:"approvals,omitempty"`
	ChangesRequested   []userResponse           `json:"changesRequested,omitempty"`
	ViewerApproved     bool                     `json:"viewerApproved"`
	ViewerHasReviewed  bool                     `json:"viewerHasReviewed"`
	Review             *store.RepoReviewSummary `json:"review,omitempty"`
}

type userResponse struct {
	Login  string `json:"login"`
	Avatar string `json:"avatar"`
}

type reviewerThreadResponse struct {
	User  userResponse          `json:"user"`
	Bot   bool                  `json:"bot,omitempty"`
	State string                `json:"state,omitempty"`
	Notes []github.ReviewerNote `json:"notes"`
}

func toUsers(in []github.User) []userResponse {
	out := make([]userResponse, 0, len(in))
	for _, u := range in {
		out = append(out, userResponse{Login: u.Login, Avatar: u.AvatarURL})
	}
	return out
}

type prFileResponse struct {
	Sha       string `json:"Sha"`
	Filename  string `json:"Filename"`
	Status    string `json:"Status"`
	Additions int    `json:"Additions"`
	Deletions int    `json:"Deletions"`
	Changes   int    `json:"Changes"`
	Patch     string `json:"Patch"`
}

func toPRResponse(owner, repo string, pr github.PR) prResponse {
	return prResponse{
		Owner:              owner,
		Repo:               repo,
		Number:             pr.Number,
		Title:              pr.Title,
		Body:               pr.Body,
		State:              pr.State,
		Merged:             pr.MergedAt != nil,
		Author:             pr.User.Login,
		AuthorAvatar:       pr.User.AvatarURL,
		HtmlUrl:            pr.HTMLURL,
		Draft:              pr.Draft,
		CreatedAt:          pr.CreatedAt,
		UpdatedAt:          pr.UpdatedAt,
		BaseSha:            pr.Base.SHA,
		BaseRef:            pr.Base.Ref,
		HeadSha:            pr.Head.SHA,
		HeadRef:            pr.Head.Ref,
		RequestedReviewers: toUsers(pr.RequestedReviewers),
	}
}

func (s *Server) handleListPRs(w http.ResponseWriter, r *http.Request) {
	owner := r.PathValue("owner")
	repo := r.PathValue("repo")
	state := r.URL.Query().Get("state")
	if state == "" {
		state = "open"
	}
	if state != "open" && state != "closed" {
		jsonError(w, "state must be open or closed", http.StatusBadRequest)
		return
	}

	start := time.Now()
	list := s.gh.ListRepoPRs
	if state == "closed" {
		list = s.gh.ListClosedRepoPRs
	}
	remote, err := list(r.Context(), owner, repo)
	if err != nil {
		slog.Error("github: list prs failed", "owner", owner, "repo", repo, "err", err)
		jsonError(w, err.Error(), http.StatusBadGateway)
		return
	}
	slog.Debug("github: list prs", "owner", owner, "repo", repo, "count", len(remote), "duration_ms", time.Since(start).Milliseconds())

	if state == "open" {
		open := make(map[int]bool, len(remote))
		for _, pr := range remote {
			open[pr.Number] = true
		}
		if len(remote) < github.PRPageSize {
			go s.reapClosed(owner, repo, open)
		} else {
			slog.Warn("reap: skipped, open pr list may be truncated", "owner", owner, "repo", repo)
		}
	}

	out := make([]prResponse, 0, len(remote))
	for _, pr := range remote {
		out = append(out, toPRResponse(owner, repo, pr))
	}
	s.enrichPRs(r.Context(), out)

	jsonOK(w, out)
}

func (s *Server) handleConversation(w http.ResponseWriter, r *http.Request) {
	owner, repo, number, ok := prPath(w, r)
	if !ok {
		return
	}
	threads, err := s.gh.GetConversation(r.Context(), owner, repo, number)
	if err != nil {
		jsonError(w, err.Error(), http.StatusBadGateway)
		return
	}
	jsonOK(w, threads)
}

func (s *Server) handlePRComments(w http.ResponseWriter, r *http.Request) {
	owner, repo, number, ok := prPath(w, r)
	if !ok {
		return
	}

	start := time.Now()

	var (
		wg          sync.WaitGroup
		reviews     []github.Review
		reviewsErr  error
		comments    []github.ReviewComment
		commentsErr error
	)
	wg.Go(func() {
		reviews, reviewsErr = s.gh.ListPRReviews(r.Context(), owner, repo, number)
	})
	wg.Go(func() {
		comments, commentsErr = s.gh.ListPRReviewComments(r.Context(), owner, repo, number)
	})
	wg.Wait()

	if commentsErr != nil {
		slog.Error("github: list pr comments failed", "owner", owner, "repo", repo, "number", number, "err", commentsErr)
		jsonError(w, commentsErr.Error(), http.StatusBadGateway)
		return
	}
	if reviewsErr != nil {
		slog.Warn("github: list pr reviews failed", "owner", owner, "repo", repo, "number", number, "err", reviewsErr)
		reviews = nil
	}

	threads := github.GroupReviewerNotes(reviews, comments)
	out := make([]reviewerThreadResponse, 0, len(threads))
	for _, t := range threads {
		out = append(out, reviewerThreadResponse{
			User:  userResponse{Login: t.User.Login, Avatar: t.User.AvatarURL},
			Bot:   t.Bot,
			State: t.State,
			Notes: t.Notes,
		})
	}
	slog.Debug("github: pr comments", "owner", owner, "repo", repo, "number", number, "reviewers", len(out), "duration_ms", time.Since(start).Milliseconds())

	jsonOK(w, out)
}

func (s *Server) handleGetPR(w http.ResponseWriter, r *http.Request) {
	owner, repo, number, ok := prPath(w, r)
	if !ok {
		return
	}

	start := time.Now()

	var (
		wg       sync.WaitGroup
		pr       *github.PR
		prErr    error
		files    []github.PRFile
		filesErr error
	)
	wg.Go(func() {
		pr, prErr = s.gh.GetPR(r.Context(), owner, repo, number)
	})
	wg.Go(func() {
		files, filesErr = s.gh.GetPRFiles(r.Context(), owner, repo, number)
	})
	wg.Wait()

	if prErr != nil {
		slog.Error("github: get pr failed", "owner", owner, "repo", repo, "number", number, "err", prErr)
		jsonError(w, prErr.Error(), http.StatusBadGateway)
		return
	}
	if filesErr != nil {
		slog.Error("github: get pr files failed", "owner", owner, "repo", repo, "number", number, "err", filesErr)
		jsonError(w, filesErr.Error(), http.StatusBadGateway)
		return
	}
	slog.Debug("github: get pr", "owner", owner, "repo", repo, "number", number, "files", len(files), "duration_ms", time.Since(start).Milliseconds())

	fileOut := make([]prFileResponse, 0, len(files))
	for _, f := range files {
		fileOut = append(fileOut, prFileResponse{
			Sha:       f.SHA,
			Filename:  f.Filename,
			Status:    f.Status,
			Additions: f.Additions,
			Deletions: f.Deletions,
			Changes:   f.Changes,
			Patch:     f.Patch,
		})
	}

	jsonOK(w, map[string]any{"pr": toPRResponse(owner, repo, *pr), "files": fileOut})
}

func (s *Server) handleListOrgs(w http.ResponseWriter, r *http.Request) {
	orgs, err := s.store.ListOrgs(r.Context())
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if orgs == nil {
		orgs = []string{}
	}
	jsonOK(w, orgs)
}

func (s *Server) handleListReposByOwner(w http.ResponseWriter, r *http.Request) {
	owner := r.PathValue("owner")
	repos, err := s.store.ListReposByOwner(r.Context(), owner)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if repos == nil {
		repos = []*store.Repo{}
	}
	jsonOK(w, repos)
}

func (s *Server) handleListRepos(w http.ResponseWriter, r *http.Request) {
	repos, err := s.store.ListRepos(r.Context())
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if repos == nil {
		repos = []*store.Repo{}
	}
	jsonOK(w, repos)
}

func (s *Server) handleAddRepo(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Owner string `json:"owner"`
		Name  string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		jsonError(w, "invalid body", http.StatusBadRequest)
		return
	}
	body.Owner = strings.TrimSpace(body.Owner)
	body.Name = strings.TrimSpace(body.Name)
	if body.Owner == "" || body.Name == "" {
		jsonError(w, "owner and name required", http.StatusBadRequest)
		return
	}
	verified, err := s.gh.GetRepository(r.Context(), body.Owner, body.Name)
	if err != nil {
		status := http.StatusBadGateway
		if errors.Is(err, github.ErrInvalidRepository) {
			status = http.StatusBadRequest
		} else if errors.Is(err, github.ErrRepositoryNotFound) {
			status = http.StatusUnprocessableEntity
		}
		jsonError(w, err.Error(), status)
		return
	}
	repo, err := s.store.AddRepo(r.Context(), verified.Owner.Login, verified.Name)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, repo)
}

func (s *Server) handleDeleteRepo(w http.ResponseWriter, r *http.Request) {
	owner := r.PathValue("owner")
	name := r.PathValue("name")
	s.squireMu.Lock()
	for _, job := range s.squires {
		if job.owner == owner && job.repo == name {
			job.cancel()
		}
	}
	if err := s.store.DeleteRepo(r.Context(), owner, name); err != nil {
		s.squireMu.Unlock()
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.squireMu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleDiff(w http.ResponseWriter, r *http.Request) {
	owner, repo, number, ok := prPath(w, r)
	if !ok {
		return
	}

	diff, err := s.gh.GetPRDiff(r.Context(), owner, repo, number)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(diff)
}

func (s *Server) handleAsset(w http.ResponseWriter, r *http.Request) {
	raw := r.URL.Query().Get("url")
	if raw == "" {
		http.Error(w, "missing url", http.StatusBadRequest)
		return
	}

	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "https") || !allowedAssetProxyHosts[parsed.Host] {
		slog.Warn("asset proxy: rejected url", "url", raw)
		http.Error(w, "url not allowed", http.StatusForbidden)
		return
	}

	method := http.MethodGet
	if r.Method == http.MethodHead {
		method = http.MethodHead
	}
	req, err := http.NewRequestWithContext(r.Context(), method, raw, nil)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	req.Header.Set("Authorization", "Bearer "+s.gh.Token())
	for _, header := range []string{"Range", "If-Range"} {
		if value := r.Header.Get(header); value != "" {
			req.Header.Set(header, value)
		}
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		if errors.Is(r.Context().Err(), context.Canceled) {
			return
		}
		slog.Error("asset proxy: fetch failed", "url", raw, "err", err)
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable {
			w.Header().Set("Content-Range", resp.Header.Get("Content-Range"))
		}
		slog.Error("asset proxy: upstream error", "url", raw, "status", resp.StatusCode)
		http.Error(w, fmt.Sprintf("github: %d", resp.StatusCode), resp.StatusCode)
		return
	}

	for _, header := range []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges", "ETag", "Last-Modified"} {
		if value := resp.Header.Get(header); value != "" {
			w.Header().Set(header, value)
		}
	}
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.WriteHeader(resp.StatusCode)
	if r.Method == http.MethodHead {
		return
	}
	io.Copy(w, resp.Body)
}

func prPath(w http.ResponseWriter, r *http.Request) (owner, repo string, number int, ok bool) {
	owner = r.PathValue("owner")
	repo = r.PathValue("repo")
	number, err := strconv.Atoi(r.PathValue("number"))
	if err != nil {
		jsonError(w, "invalid pr number", http.StatusBadRequest)
		return "", "", 0, false
	}
	return owner, repo, number, true
}

func jsonOK(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func jsonError(w http.ResponseWriter, msg string, code int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
