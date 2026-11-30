package reviewer

import (
	"path"
	"strconv"
	"strings"
)

type reviewFile struct {
	Path    string `json:"path"`
	Diff    string `json:"diff"`
	Added   int    `json:"added"`
	Deleted int    `json:"deleted"`
	Skipped bool   `json:"skipped"`
}

func reviewFiles(diff string) []reviewFile {
	var files []reviewFile
	for _, section := range strings.Split("\n"+diff, "\ndiff --git ")[1:] {
		lines := strings.Split(section, "\n")
		name := ""
		if i := strings.LastIndex(lines[0], " b/"); i >= 0 {
			name = lines[0][i+3:]
		} else if i := strings.LastIndex(lines[0], ` "b/`); i >= 0 {
			name = decodeReviewPath(lines[0][i+1:])
		}
		file := reviewFile{Diff: "diff --git " + section}
		for _, line := range lines[1:] {
			switch {
			case strings.HasPrefix(line, "+++ ") && line != "+++ /dev/null":
				name = decodeReviewPath(line[4:])
			case strings.HasPrefix(line, "--- ") && name == "":
				name = decodeReviewPath(line[4:])
			case strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++ "):
				file.Added++
			case strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "--- "):
				file.Deleted++
			}
		}
		file.Path = name
		switch path.Base(name) {
		case "package-lock.json", "npm-shrinkwrap.json", "yarn.lock", "pnpm-lock.yaml", "bun.lock", "bun.lockb", "deno.lock", "Cargo.lock", "go.sum", "Gemfile.lock", "composer.lock", "poetry.lock", "uv.lock", "Pipfile.lock", "mix.lock", "flake.lock", "packages.lock.json", "Package.resolved", "gradle.lockfile", ".terraform.lock.hcl":
			file.Skipped = true
		}
		files = append(files, file)
	}
	return files
}

func decodeReviewPath(value string) string {
	if decoded, err := strconv.Unquote(value); err == nil {
		value = decoded
	}
	if strings.HasPrefix(value, "a/") || strings.HasPrefix(value, "b/") {
		return value[2:]
	}
	return value
}
