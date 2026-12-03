package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
)

var ErrInvalidRepository = errors.New("invalid repository name; use owner/repo")
var ErrRepositoryNotFound = errors.New("repository not found or not accessible with your GitHub credentials")

var repositoryOwnerPattern = regexp.MustCompile(`^[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,37}[a-zA-Z0-9])?$`)
var repositoryNamePattern = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,100}$`)

type Repository struct {
	Name  string `json:"name"`
	Owner User   `json:"owner"`
}

func (c *Client) GetRepository(ctx context.Context, owner, name string) (*Repository, error) {
	if !repositoryOwnerPattern.MatchString(owner) || !repositoryNamePattern.MatchString(name) || name == "." || name == ".." {
		return nil, ErrInvalidRepository
	}
	resp, err := c.do(ctx, http.MethodGet, "/repos/"+url.PathEscape(owner)+"/"+url.PathEscape(name))
	if err != nil {
		return nil, fmt.Errorf("could not verify repository with GitHub: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrRepositoryNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("could not verify repository with GitHub (HTTP %d); repository was not added", resp.StatusCode)
	}
	var repo Repository
	if err := json.NewDecoder(resp.Body).Decode(&repo); err != nil {
		return nil, fmt.Errorf("could not read repository details from GitHub: %w", err)
	}
	if repo.Owner.Login == "" || repo.Name == "" {
		return nil, fmt.Errorf("GitHub returned incomplete repository details; repository was not added")
	}
	return &repo, nil
}
