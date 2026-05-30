package gitops

import (
	"fmt"
	"os"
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

type Options struct {
	SSHKey     string
	AutoStash  bool
	StashLabel string
}

func runGitSSH(dir string, sshKey string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if sshKey != "" {
		cmd.Env = append(os.Environ(),
			fmt.Sprintf(`GIT_SSH_COMMAND=ssh -i "%s" -o IdentitiesOnly=yes -o StrictHostKeyChecking=no`, sshKey),
		)
	}
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func runGit(dir string, args ...string) (string, error) {
	return runGitSSH(dir, "", args...)
}

func GetStatus(path string) RepoStatus {
	return GetStatusSSH(path, "")
}

func GetStatusSSH(path string, sshKey string) RepoStatus {
	name := filepath.Base(path)
	s := RepoStatus{Name: name, Path: path}

	if _, err := runGitSSH(path, sshKey, "rev-parse", "--git-dir"); err != nil {
		s.Error = "not a git repo"
		return s
	}

	if branch, err := runGitSSH(path, sshKey, "rev-parse", "--abbrev-ref", "HEAD"); err == nil {
		s.Branch = branch
	}

	if out, err := runGitSSH(path, sshKey, "rev-list", "--count", "--left-right", "@{upstream}...HEAD"); err == nil {
		parts := strings.Split(out, "\t")
		if len(parts) == 2 {
			s.Behind, _ = strconv.Atoi(parts[0])
			s.Ahead, _ = strconv.Atoi(parts[1])
		}
	}

	if out, err := runGitSSH(path, sshKey, "diff", "--name-only"); err == nil {
		list := nonEmptyLines(out)
		s.Unstaged = len(list)
		s.Modified += len(list)
	}

	if out, err := runGitSSH(path, sshKey, "diff", "--cached", "--name-only"); err == nil {
		list := nonEmptyLines(out)
		s.Staged = len(list)
		s.Modified += len(list)
	}

	if out, err := runGitSSH(path, sshKey, "ls-files", "--others", "--exclude-standard"); err == nil {
		list := nonEmptyLines(out)
		s.Untracked = len(list)
	}

	if out, err := runGitSSH(path, sshKey, "stash", "list"); err == nil {
		if out == "" {
			s.StashCount = 0
		} else {
			s.StashCount = len(nonEmptyLines(out))
		}
	}

	s.Clean = s.Staged == 0 && s.Unstaged == 0 && s.Untracked == 0

	return s
}

func Pull(path string, opts Options) (string, error) {
	var msgs []string
	status := GetStatusSSH(path, opts.SSHKey)
	if !status.Clean && !opts.AutoStash {
		return "", fmt.Errorf("%s: working tree not clean (%d staged, %d unstaged, %d untracked). Use --autostash or set auto_stash: true in config",
			filepath.Base(path), status.Staged, status.Unstaged, status.Untracked)
	}

	stashLabel := opts.StashLabel
	if stashLabel == "" {
		stashLabel = "gitmgr-autostash"
	}

	stashMsg := ""
	if !status.Clean {
		out, err := runGitSSH(path, opts.SSHKey, "stash", "push", "-u", "-m", stashLabel)
		if err != nil {
			return out, fmt.Errorf("stash failed: %s", err)
		}
		stashMsg = " (stashed local changes)"
		msgs = append(msgs, out)
	}

	out, err := runGitSSH(path, opts.SSHKey, "pull", "--rebase")
	if err != nil {
		if stashMsg != "" {
			runGitSSH(path, opts.SSHKey, "stash", "pop")
		}
		return strings.Join(append(msgs, out), "\n"), fmt.Errorf("pull %s: %s", filepath.Base(path), err)
	}
	msgs = append(msgs, out)

	if stashMsg != "" {
		out, err := runGitSSH(path, opts.SSHKey, "stash", "pop")
		if err != nil {
			msgs = append(msgs, "WARNING: failed to pop stash, please resolve manually:\n"+out)
		} else {
			msgs = append(msgs, out)
		}
	}

	return strings.Join(msgs, "\n") + stashMsg, nil
}

func Push(path string, sshKey string) (string, error) {
	out, err := runGitSSH(path, sshKey, "push")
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
	status := GetStatus(path)
	if !status.Clean {
		return "", fmt.Errorf("%s: working tree not clean (%d staged, %d unstaged, %d untracked)",
			filepath.Base(path), status.Staged, status.Unstaged, status.Untracked)
	}
	out, err := runGit(path, "checkout", branch)
	if err != nil {
		return out, fmt.Errorf("checkout %s@%s: %s", filepath.Base(path), branch, err)
	}
	return out, nil
}

func Fetch(path string, sshKey string) (string, error) {
	out, err := runGitSSH(path, sshKey, "fetch", "--all", "--prune")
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

func Stash(path string, label string) (string, error) {
	out, err := runGit(path, "stash", "push", "-u", "-m", label)
	if err != nil {
		return out, fmt.Errorf("stash %s: %s", filepath.Base(path), err)
	}
	return out, nil
}

func StashPop(path string) (string, error) {
	out, err := runGit(path, "stash", "pop")
	if err != nil {
		return out, fmt.Errorf("stash pop %s: %s", filepath.Base(path), err)
	}
	return out, nil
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
