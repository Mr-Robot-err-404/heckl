package server

import (
	"net/http"
	"sort"

	"github.com/Mr-Robot-err-404/heckl/internal/store"
)

func (s *Server) handleRepoConfig(w http.ResponseWriter, r *http.Request) {
	repos, err := s.store.ListRepos(r.Context())
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	rows := make([]store.RepoSetup, 0, len(repos))
	for _, repo := range repos {
		row, err := s.store.RepoSetup(r.Context(), repo.Owner, repo.Name)
		if err != nil {
			jsonError(w, err.Error(), http.StatusInternalServerError)
			return
		}
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Repo < rows[j].Repo })
	jsonOK(w, rows)
}
