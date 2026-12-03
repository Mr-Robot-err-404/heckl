package preflight

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"

	"github.com/Mr-Robot-err-404/heckl/internal/bundle"
	"github.com/Mr-Robot-err-404/heckl/internal/config"
	"github.com/Mr-Robot-err-404/heckl/internal/ghauth"
	"github.com/Mr-Robot-err-404/heckl/internal/reviewer"
	"github.com/Mr-Robot-err-404/heckl/internal/store"
)

type Status int

const (
	OK Status = iota
	Warn
	Fail
)

type Check struct {
	Name   string
	Status Status
	Detail string
	Hint   string
}

func Run(ctx context.Context, cfg *config.Config) []Check {
	checks := []Check{
		binary("git", true, "install git - clones and worktrees are done with it, not delegated to an agent"),
		binary("opencode", true, "install opencode: https://opencode.ai - reviews cannot run without it"),
		agentFiles(cfg),
		pluginFiles(cfg),
		database(cfg),
		token(cfg),
	}
	if cfg.Tmux.Enabled {
		checks = append(checks,
			binary("tmux", false, "install tmux, or set tmux.enabled = false - line picking will not open sessions without it"),
			binary(cfg.Tmux.Editor, false, fmt.Sprintf("install %s, or point tmux.editor at an editor you have", cfg.Tmux.Editor)),
		)
	}
	return checks
}

func Failed(checks []Check) bool {
	for _, c := range checks {
		if c.Status == Fail {
			return true
		}
	}
	return false
}

func binary(name string, required bool, hint string) Check {
	path, err := exec.LookPath(name)
	if err == nil {
		return Check{Name: name, Status: OK, Detail: path}
	}
	status := Warn
	if required {
		status = Fail
	}
	return Check{Name: name, Status: status, Detail: "not on PATH", Hint: hint}
}

func agentFiles(cfg *config.Config) Check {
	dir := filepath.Join(cfg.OpenCode.ProjectDir, ".opencode")

	bundled, err := bundle.Agents()
	if err != nil {
		return Check{Name: "opencode agents", Status: Fail, Detail: err.Error()}
	}

	for _, agent := range reviewer.AgentOrder() {
		name := agent + ".md"
		if !slices.Contains(bundled, name) {
			return Check{
				Name:   "opencode agents",
				Status: Fail,
				Detail: "agent " + agent + " has no " + name + " in the bundle",
				Hint:   "agent names in reviewer.AgentOrder must match the filenames under internal/bundle/agents - opencode resolves the agent by filename",
			}
		}
		if _, err := os.Stat(filepath.Join(dir, "agents", name)); err != nil {
			return Check{
				Name:   "opencode agents",
				Status: Fail,
				Detail: name + " not found under " + dir,
				Hint:   "run `heckl setup` to write the bundled agents, or point opencode.project_dir at a directory that has them",
			}
		}
	}
	return Check{Name: "opencode agents", Status: OK, Detail: dir}
}

func pluginFiles(cfg *config.Config) Check {
	dir := filepath.Join(cfg.OpenCode.ProjectDir, ".opencode")

	names, err := bundle.Plugins()
	if err != nil {
		return Check{Name: "opencode plugins", Status: Fail, Detail: err.Error()}
	}

	for _, name := range names {
		if _, err := os.Stat(filepath.Join(dir, "plugins", name)); err != nil {
			return Check{
				Name:   "opencode plugins",
				Status: Fail,
				Detail: name + " not found under " + dir,
				Hint:   "run `heckl setup` to write the bundled plugins, or point opencode.project_dir at a directory that has them",
			}
		}
	}
	return Check{Name: "opencode plugins", Status: OK, Detail: dir}
}

func database(cfg *config.Config) Check {
	path := cfg.Server.Database
	if _, err := os.Stat(path); err != nil {
		return Check{
			Name:   "database",
			Status: Fail,
			Detail: "missing: " + path,
			Hint:   "run `heckl setup`, or `heckl migrate up`",
		}
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		return Check{Name: "database", Status: Fail, Detail: err.Error()}
	}
	defer db.Close()

	pending, err := store.PendingMigrations(db)
	if err != nil {
		return Check{Name: "database", Status: Fail, Detail: err.Error(), Hint: "run `heckl migrate up`"}
	}
	if pending > 0 {
		return Check{
			Name:   "database",
			Status: Fail,
			Detail: fmt.Sprintf("%d migration(s) pending", pending),
			Hint:   "run `heckl migrate up`",
		}
	}
	rows, err := db.Query("SELECT setup_bash, setup_notes, squire_status, squire_error, squire_request FROM repos LIMIT 0")
	if err != nil {
		return Check{Name: "database", Status: Fail, Detail: "repository setup schema is outdated", Hint: "the base schema changed; reset the local database with `heckl migrate reset`, then `heckl migrate up` (deletes local data)"}
	}
	rows.Close()
	return Check{Name: "database", Status: OK, Detail: path}
}

func token(cfg *config.Config) Check {
	tok, err := ghauth.Resolve(ghauth.Options{
		TokenFile: cfg.GitHub.TokenFile,
		UseGHCLI:  cfg.GitHub.UseGHCLI,
	})
	if err != nil {
		return Check{
			Name:   "github auth",
			Status: Fail,
			Detail: "no token",
			Hint:   "run `heckl setup` to sign in, or export GITHUB_TOKEN",
		}
	}
	return Check{Name: "github auth", Status: OK, Detail: string(tok.Source)}
}
