package bundle

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

//go:embed agents plugins
var files embed.FS

type Result struct {
	Written  []string
	Kept     []string
	BackedUp []string
}

func Write(projectDir string) (Result, error) {
	var res Result

	err := fs.WalkDir(files, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}

		dest := filepath.Join(projectDir, ".opencode", path)
		data, err := files.ReadFile(path)
		if err != nil {
			return err
		}
		previous, err := os.ReadFile(dest)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err == nil {
			if bytes.Equal(previous, data) {
				res.Kept = append(res.Kept, path)
				return nil
			}
			backup := filepath.Join(projectDir, ".opencode", "heckl-backups", fmt.Sprintf("%x", sha256.Sum256(previous)), path)
			if err := os.MkdirAll(filepath.Dir(backup), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(backup, previous, 0o600); err != nil {
				return err
			}
			res.BackedUp = append(res.BackedUp, backup)
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dest, data, 0o644); err != nil {
			return err
		}
		res.Written = append(res.Written, path)
		return nil
	})
	if err != nil {
		return res, fmt.Errorf("bundle: write to %s: %w", projectDir, err)
	}
	return res, nil
}

func Check(projectDir string) error {
	return fs.WalkDir(files, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		expected, err := files.ReadFile(path)
		if err != nil {
			return err
		}
		dest := filepath.Join(projectDir, ".opencode", path)
		actual, err := os.ReadFile(dest)
		if err != nil {
			return fmt.Errorf("bundle file unavailable: %s - run `heckl setup`: %w", dest, err)
		}
		if !bytes.Equal(actual, expected) {
			return fmt.Errorf("bundle file is outdated or modified: %s - run `heckl setup`, then restart the OpenCode server to reload agents and plugins", dest)
		}
		return nil
	})
}

func Agents() ([]string, error) { return names("agents") }

func Plugins() ([]string, error) { return names("plugins") }

func names(dir string) ([]string, error) {
	entries, err := files.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out, nil
}
