package server

import (
	"net/http"
	"sort"
)

type repoConfig struct {
	Repo         string `json:"repo"`
	SetupCommand string `json:"setupCommand"`
}

func (s *Server) handleRepoConfig(w http.ResponseWriter, r *http.Request) {
	repos, err := s.store.ListRepos(r.Context())
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	commands := make(map[string]string)
	for _, repo := range repos {
		key := repo.Owner + "/" + repo.Name
		commands[key] = s.cfg.Tmux.Prepare[key]
	}
	for repo, command := range s.cfg.Tmux.Prepare {
		commands[repo] = command
	}
	rows := make([]repoConfig, 0, len(commands))
	for repo, command := range commands {
		rows = append(rows, repoConfig{Repo: repo, SetupCommand: command})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Repo < rows[j].Repo })
	jsonOK(w, rows)
}
