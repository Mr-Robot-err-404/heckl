package store

import (
	"context"
	"database/sql"
)

type RepoSetup struct {
	Repo         string `json:"repo"`
	SetupCommand string `json:"setupCommand"`
	Notes        string `json:"notes"`
	Status       string `json:"status"`
	Error        string `json:"error"`
	Request      string `json:"request"`
}

func (s *Store) RepoSetup(ctx context.Context, owner, repo string) (RepoSetup, error) {
	row, err := s.queries.GetRepoSetup(ctx, GetRepoSetupParams{Owner: owner, Name: repo})
	if err != nil {
		return RepoSetup{}, err
	}
	return RepoSetup{Repo: owner + "/" + repo, SetupCommand: row.SetupBash, Notes: row.SetupNotes, Status: row.SquireStatus, Error: row.SquireError, Request: row.SquireRequest}, nil
}

func (s *Store) SaveRepoSetup(ctx context.Context, owner, repo, script, notes string) error {
	count, err := s.queries.SaveRepoSetup(ctx, SaveRepoSetupParams{Owner: owner, Name: repo, SetupBash: script, SetupNotes: notes})
	if err == nil && count == 0 {
		return sql.ErrNoRows
	}
	return err
}

func (s *Store) SquireStatus(ctx context.Context, owner, repo, status, detail, request string) error {
	count, err := s.queries.SetSquireStatus(ctx, SetSquireStatusParams{Owner: owner, Name: repo, SquireStatus: status, SquireError: detail, SquireRequest: request})
	if err == nil && count == 0 {
		return sql.ErrNoRows
	}
	return err
}

func (s *Store) InterruptSquires(ctx context.Context) error {
	return s.queries.InterruptSquires(ctx)
}
