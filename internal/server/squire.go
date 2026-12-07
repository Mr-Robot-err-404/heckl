package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os/exec"
	"strings"
	"time"

	"github.com/Mr-Robot-err-404/heckl/internal/opencode"
)

type squireJob struct {
	owner    string
	repo     string
	request  string
	sha      string
	files    []string
	session  string
	ctx      context.Context
	cancel   context.CancelFunc
	saved    bool
	saving   bool
	activity string
}

func (s *Server) handleStartSquire(w http.ResponseWriter, r *http.Request) {
	owner, repo := r.PathValue("owner"), r.PathValue("repo")
	if _, err := s.store.RepoSetup(r.Context(), owner, repo); err != nil {
		jsonError(w, "repository is not configured", http.StatusNotFound)
		return
	}
	var body struct {
		Request string `json:"request"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16000)).Decode(&body); err != nil || strings.TrimSpace(body.Request) == "" {
		jsonError(w, "provide a setup request", http.StatusBadRequest)
		return
	}
	s.squireMu.Lock()
	defer s.squireMu.Unlock()
	for _, job := range s.squires {
		if job.owner == owner && job.repo == repo {
			jsonError(w, "Squire is already working on this repo", http.StatusConflict)
			return
		}
	}
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	token := hex.EncodeToString(random[:])
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	job := &squireJob{owner: owner, repo: repo, request: body.Request, ctx: ctx, cancel: cancel, activity: "Fetching repository snapshot"}
	if err := s.store.SquireStatus(r.Context(), owner, repo, "running", "", body.Request); err != nil {
		cancel()
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.squires[token] = job
	go s.runSquire(token, job)
	w.WriteHeader(http.StatusAccepted)
	jsonOK(w, map[string]string{"status": "running"})
}

func (s *Server) handleCancelSquire(w http.ResponseWriter, r *http.Request) {
	s.squireMu.Lock()
	defer s.squireMu.Unlock()
	for _, job := range s.squires {
		if job.owner == r.PathValue("owner") && job.repo == r.PathValue("repo") {
			job.activity = "Cancelling request"
			job.cancel()
		}
	}
	jsonOK(w, map[string]string{"status": "cancelling"})
}

func (s *Server) squireURL() string {
	host, port, err := net.SplitHostPort(s.cfg.Server.Addr)
	if err != nil {
		return ""
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port) + "/api/squire/"
}

func (s *Server) runSquire(token string, job *squireJob) {
	err := s.inspectSetup(token, job)
	job.cancel()
	if job.session != "" && err != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if abortErr := s.oc.WithContext(ctx).Abort(job.session); abortErr != nil {
			slog.Warn("squire: interrupt failed", "session", job.session, "err", abortErr)
		}
		cancel()
	}
	persist, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	status, detail := "done", ""
	if err != nil {
		status, detail = "error", err.Error()
	}
	if saveErr := s.store.SquireStatus(persist, job.owner, job.repo, status, detail, job.request); saveErr != nil {
		slog.Error("squire: save outcome", "err", saveErr)
	}
	cancel()
	s.squireMu.Lock()
	delete(s.squires, token)
	s.squireMu.Unlock()
	if job.session != "" {
		cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		client := s.oc.WithContext(cleanup)
		if deleteErr := client.DeleteSession(job.session); deleteErr != nil {
			slog.Warn("squire: session cleanup failed", "session", job.session, "err", deleteErr)
		} else if forgetErr := s.store.ForgetOpencodeSession(cleanup, job.session); forgetErr != nil {
			slog.Warn("squire: forget session", "err", forgetErr)
		}
	}
}

func (s *Server) inspectSetup(token string, job *squireJob) error {
	sha, files, err := s.checkout.SetupSnapshot(job.ctx, job.owner, job.repo)
	if err != nil {
		return err
	}
	s.squireMu.Lock()
	job.sha, job.files = sha, files
	job.activity = "Starting OpenCode session"
	s.squireMu.Unlock()
	client := s.oc.WithContext(job.ctx)
	agents, err := client.Agents()
	if err != nil {
		return err
	}
	var model *opencode.ModelRef
	found := false
	for _, agent := range agents {
		if agent.Name == "squire" {
			model, found = agent.Model, true
			break
		}
	}
	if !found {
		return fmt.Errorf("Squire agent is unavailable; run heckl setup and restart OpenCode")
	}
	permissions := []opencode.PermissionRule{{Action: "*", Resource: "*", Effect: "deny"}}
	for _, name := range []string{"squire_files", "squire_file", "squire_setup", "squire_save"} {
		permissions = append(permissions, opencode.PermissionRule{Action: name, Resource: "*", Effect: "allow"})
	}
	session, err := client.CreateSession(opencode.CreateSessionRequest{
		Title:      "Squire: " + job.owner + "/" + job.repo,
		Agent:      "squire",
		Model:      model,
		Permission: permissions,
		Metadata:   map[string]any{"hecklSquireURL": s.squireURL() + token},
	})
	if err != nil {
		return err
	}
	s.squireMu.Lock()
	job.session = session.ID
	s.squireMu.Unlock()
	if err := s.store.TrackOpencodeSession(job.ctx, session.ID, job.owner, job.repo, 0, "squire"); err != nil {
		return err
	}
	s.squireActivity(job, "Waiting for the model to inspect the repository")
	message, err := client.Prompt(session.ID, opencode.PromptRequest{Text: fmt.Sprintf("Manage setup for %s/%s at default-branch commit %s. Request: %s\nRead the existing setup and inspect repository files using your Squire tools. Finish with squire_save. Do not execute setup or modify source files.", job.owner, job.repo, sha, job.request)})
	if err != nil {
		return err
	}
	s.squireMu.Lock()
	saved := job.saved
	s.squireMu.Unlock()
	if !saved {
		if message.Info.HasError() {
			return fmt.Errorf("Squire failed: %s", message.Info.Error)
		}
		return fmt.Errorf("Squire finished without saving a setup result")
	}
	return nil
}

func (s *Server) handleSquireTool(w http.ResponseWriter, r *http.Request) {
	s.squireMu.Lock()
	job := s.squires[r.PathValue("token")]
	if job == nil || job.ctx.Err() != nil || job.saved || job.saving {
		s.squireMu.Unlock()
		jsonError(w, "Squire request is no longer active", http.StatusGone)
		return
	}
	owner, repo, sha, files := job.owner, job.repo, job.sha, job.files
	s.squireMu.Unlock()
	var body struct {
		Operation string `json:"operation"`
		File      string `json:"file"`
		Offset    int    `json:"offset"`
		Script    string `json:"script"`
		Notes     string `json:"notes"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128000)).Decode(&body); err != nil {
		jsonError(w, "invalid tool request", http.StatusBadRequest)
		return
	}
	if body.Offset < 0 || body.Offset > 100000000 {
		jsonError(w, "invalid offset", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(job.ctx, 30*time.Second)
	defer cancel()
	switch body.Operation {
	case "setup":
		s.squireActivity(job, "Reading saved setup and prerequisites")
		row, err := s.store.RepoSetup(ctx, owner, repo)
		if err != nil {
			jsonError(w, err.Error(), http.StatusInternalServerError)
			return
		}
		jsonOK(w, row)
	case "files":
		s.squireActivity(job, "Inspecting repository file list")
		end := min(body.Offset+300, len(files))
		if body.Offset > len(files) {
			jsonError(w, "offset exceeds file count", http.StatusBadRequest)
			return
		}
		jsonOK(w, map[string]any{"files": files[body.Offset:end], "nextOffset": nextSquireOffset(end, len(files))})
	case "file":
		allowed := false
		for _, file := range files {
			if file == body.File {
				allowed = true
				break
			}
		}
		base := body.File[strings.LastIndex(body.File, "/")+1:]
		if !allowed || (strings.HasPrefix(base, ".env") && base != ".env.example" && base != ".env.sample" && base != ".env.template") {
			jsonError(w, "only tracked non-secret files and .env examples are available", http.StatusForbidden)
			return
		}
		s.squireActivity(job, "Inspecting "+body.File)
		data, err := s.checkout.FileAt(ctx, owner, repo, sha, "", body.File)
		if err != nil {
			jsonError(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if strings.ContainsRune(string(data), '\x00') || body.Offset > len(data) {
			jsonError(w, "binary file or invalid offset", http.StatusBadRequest)
			return
		}
		end := min(body.Offset+12000, len(data))
		jsonOK(w, map[string]any{"content": string(data[body.Offset:end]), "nextOffset": nextSquireOffset(end, len(data))})
	case "save":
		s.squireActivity(job, "Checking Bash syntax and saving setup")
		if strings.TrimSpace(body.Notes) == "" {
			jsonError(w, "provide a summary and prerequisites", http.StatusBadRequest)
			return
		}
		cmd := exec.CommandContext(ctx, "bash", "-n")
		cmd.Stdin = strings.NewReader(body.Script)
		if out, err := cmd.CombinedOutput(); err != nil {
			jsonError(w, "invalid Bash: "+string(out), http.StatusBadRequest)
			return
		}
		s.squireMu.Lock()
		if job.ctx.Err() != nil || job.saved || job.saving {
			s.squireMu.Unlock()
			jsonError(w, "request expired or already saved", http.StatusGone)
			return
		}
		job.saving = true
		s.squireMu.Unlock()
		err := s.store.SaveRepoSetup(ctx, owner, repo, body.Script, body.Notes)
		s.squireMu.Lock()
		job.saving = false
		job.saved = err == nil
		if err == nil {
			job.activity = "Setup saved, finishing request"
		}
		s.squireMu.Unlock()
		if err != nil {
			jsonError(w, err.Error(), http.StatusInternalServerError)
			return
		}
		jsonOK(w, map[string]string{"status": "saved"})
	default:
		jsonError(w, "unknown operation", http.StatusBadRequest)
	}
}

func (s *Server) squireActivity(job *squireJob, activity string) {
	s.squireMu.Lock()
	defer s.squireMu.Unlock()
	if job.ctx.Err() == nil {
		job.activity = activity
	}
}

func nextSquireOffset(end, total int) any {
	if end < total {
		return end
	}
	return nil
}
