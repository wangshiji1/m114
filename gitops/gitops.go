package gitops

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

type RepoStatus struct {
	Name       string
	Path       string
	Branch     string
	Ahead      int
	Behind     int
	Staged     int
	Unstaged   int
	Untracked  int
	Modified   int
	StashCount int
	Clean      bool
	Error      string
}

func runGit(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func GetStatus(path string) RepoStatus {
	name := filepath.Base(path)
	s := RepoStatus{Name: name, Path: path}

	if _, err := runGit(path, "rev-parse", "--git-dir"); err != nil {
		s.Error = "not a git repo"
		return s
	}

	if branch, err := runGit(path, "rev-parse", "--abbrev-ref", "HEAD"); err == nil {
		s.Branch = branch
	}

	if out, err := runGit(path, "rev-list", "--count", "--left-right", "@{upstream}...HEAD"); err == nil {
		parts := strings.Split(out, "\t")
		if len(parts) == 2 {
			s.Behind, _ = strconv.Atoi(parts[0])
			s.Ahead, _ = strconv.Atoi(parts[1])
		}
	}

	if out, err := runGit(path, "diff", "--name-only"); err == nil {
		list := nonEmptyLines(out)
		s.Unstaged = len(list)
		s.Modified += len(list)
	}

	if out, err := runGit(path, "diff", "--cached", "--name-only"); err == nil {
		list := nonEmptyLines(out)
		s.Staged = len(list)
		s.Modified += len(list)
	}

	if out, err := runGit(path, "ls-files", "--others", "--exclude-standard"); err == nil {
		list := nonEmptyLines(out)
		s.Untracked = len(list)
	}

	if out, err := runGit(path, "stash", "list"); err == nil {
		if out == "" {
			s.StashCount = 0
		} else {
			s.StashCount = len(nonEmptyLines(out))
		}
	}

	s.Clean = s.Staged == 0 && s.Unstaged == 0 && s.Untracked == 0

	return s
}

func Pull(path string) (string, error) {
	out, err := runGit(path, "pull", "--rebase")
	if err != nil {
		return out, fmt.Errorf("pull %s: %s", filepath.Base(path), err)
	}
	return out, nil
}

func Push(path string) (string, error) {
	out, err := runGit(path, "push")
	if err != nil {
		return out, fmt.Errorf("push %s: %s", filepath.Base(path), err)
	}
	return out, nil
}

func Commit(path string, message string) (string, error) {
	if _, err := runGit(path, "add", "-A"); err != nil {
		return "", fmt.Errorf("add %s: %s", filepath.Base(path), err)
	}
	out, err := runGit(path, "commit", "-m", message)
	if err != nil {
		return out, fmt.Errorf("commit %s: %s", filepath.Base(path), err)
	}
	return out, nil
}

func Checkout(path string, branch string) (string, error) {
	out, err := runGit(path, "checkout", branch)
	if err != nil {
		return out, fmt.Errorf("checkout %s@%s: %s", filepath.Base(path), branch, err)
	}
	return out, nil
}

func Fetch(path string) (string, error) {
	out, err := runGit(path, "fetch", "--all", "--prune")
	if err != nil {
		return out, fmt.Errorf("fetch %s: %s", filepath.Base(path), err)
	}
	return out, nil
}

func ListBranches(path string) ([]string, error) {
	out, err := runGit(path, "branch", "--format=%(refname:short)")
	if err != nil {
		return nil, fmt.Errorf("branch list %s: %w", filepath.Base(path), err)
	}
	return nonEmptyLines(out), nil
}

func nonEmptyLines(s string) []string {
	var result []string
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			result = append(result, line)
		}
	}
	return result
}
