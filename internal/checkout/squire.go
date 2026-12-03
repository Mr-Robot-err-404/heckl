package checkout

import (
	"context"
	"strings"
)

func (m *Manager) SetupSnapshot(ctx context.Context, owner, repo string) (string, []string, error) {
	unlock := m.lockFor(owner + "/" + repo)
	defer unlock()
	directory := m.repoPath(owner, repo)
	if err := m.ensureClone(ctx, owner, repo, directory); err != nil {
		return "", nil, err
	}
	if err := runGit(ctx, directory, "fetch", "--no-tags", "origin", "HEAD"); err != nil {
		return "", nil, err
	}
	sha, err := gitOutput(ctx, directory, "rev-parse", "FETCH_HEAD^{commit}")
	if err != nil {
		return "", nil, err
	}
	files, err := gitOutput(ctx, directory, "ls-tree", "-r", "-z", "--name-only", sha)
	return sha, strings.Split(strings.TrimRight(files, "\x00"), "\x00"), err
}
