package server

import (
	"net/http"
	"sort"

	"github.com/Mr-Robot-err-404/heckl/internal/store"
)

type repoConfigResponse struct {
	store.RepoSetup
	Activity   string `json:"activity"`
	SetupSaved bool   `json:"setupSaved"`
}

func (s *Server) handleRepoConfig(w http.ResponseWriter, r *http.Request) {
	repos, err := s.store.ListRepos(r.Context())
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	rows := make([]repoConfigResponse, 0, len(repos))
	for _, repo := range repos {
		row, err := s.store.RepoSetup(r.Context(), repo.Owner, repo.Name)
		if err != nil {
			jsonError(w, err.Error(), http.StatusInternalServerError)
			return
		}
		response := repoConfigResponse{RepoSetup: row, SetupSaved: row.Status == "done"}
		s.squireMu.Lock()
		for _, job := range s.squires {
			if job.owner == repo.Owner && job.repo == repo.Name {
				response.Activity, response.SetupSaved = job.activity, job.saved
				break
			}
		}
		s.squireMu.Unlock()
		rows = append(rows, response)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Repo < rows[j].Repo })
	jsonOK(w, rows)
}
