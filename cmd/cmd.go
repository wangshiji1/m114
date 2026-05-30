package cmd

import (
	"fmt"
	"os"
	"sync"

	"gitmgr/config"
	"gitmgr/display"
	"gitmgr/gitops"

	"github.com/spf13/cobra"
)

var cfgFile string

func NewRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "gitmgr",
		Short: "Git multi-repo manager — batch pull/push/commit/checkout with status overview",
	}

	root.PersistentFlags().StringVarP(&cfgFile, "config", "c", "", "config file path (default: gitmgr.yaml in current dir or home)")

	root.AddCommand(newStatusCmd())
	root.AddCommand(newPullCmd())
	root.AddCommand(newPushCmd())
	root.AddCommand(newCommitCmd())
	root.AddCommand(newCheckoutCmd())
	root.AddCommand(newFetchCmd())
	root.AddCommand(newInitCmd())
	root.AddCommand(newBranchCmd())

	return root
}

func loadConfig() (*config.Config, error) {
	path := cfgFile
	if path == "" {
		path = config.FindConfigFile()
	}
	if path == "" {
		return nil, fmt.Errorf("no config file found. Run 'gitmgr init' to create one, or use -c flag")
	}
	return config.Load(path)
}

func forEachRepo(cfg *config.Config, parallel bool, fn func(repo config.Repo)) {
	if parallel {
		var wg sync.WaitGroup
		for _, r := range cfg.Repos {
			wg.Add(1)
			go func(repo config.Repo) {
				defer wg.Done()
				fn(repo)
			}(r)
		}
		wg.Wait()
	} else {
		for _, r := range cfg.Repos {
			fn(r)
		}
	}
}

func newStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show status of all repositories",
		Run: func(cmd *cobra.Command, args []string) {
			cfg, err := loadConfig()
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}

			statuses := make([]gitops.RepoStatus, len(cfg.Repos))
			var wg sync.WaitGroup
			for i, r := range cfg.Repos {
				wg.Add(1)
				go func(idx int, repo config.Repo) {
					defer wg.Done()
					sshKey := repo.GetSSHKey(cfg.DefaultSSHKey)
					statuses[idx] = gitops.GetStatusSSH(repo.Path, sshKey)
					statuses[idx].Name = repo.Name
				}(i, r)
			}
			wg.Wait()

			display.StatusTable(statuses)
			display.Summary(statuses)
		},
	}
}

func newPullCmd() *cobra.Command {
	var autoStash bool
	cmd := &cobra.Command{
		Use:   "pull",
		Short: "Batch git pull (rebase) for all repositories",
		Run: func(cmd *cobra.Command, args []string) {
			cfg, err := loadConfig()
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}

			useAutoStash := autoStash || cfg.AutoStash

			fmt.Println("==> Pulling all repositories...")
			forEachRepo(cfg, false, func(repo config.Repo) {
				sshKey := repo.GetSSHKey(cfg.DefaultSSHKey)
				opts := gitops.Options{
					SSHKey:    sshKey,
					AutoStash: useAutoStash,
				}
				out, err := gitops.Pull(repo.Path, opts)
				display.OpResult(repo.Name, "pull", out, err)
			})
		},
	}
	cmd.Flags().BoolVarP(&autoStash, "autostash", "s", false, "Automatically stash local changes before pull, pop after (overrides config)")
	return cmd
}

func newPushCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "push",
		Short: "Batch git push for all repositories",
		Run: func(cmd *cobra.Command, args []string) {
			cfg, err := loadConfig()
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}

			fmt.Println("==> Pushing all repositories...")
			forEachRepo(cfg, false, func(repo config.Repo) {
				sshKey := repo.GetSSHKey(cfg.DefaultSSHKey)
				out, err := gitops.Push(repo.Path, sshKey)
				display.OpResult(repo.Name, "push", out, err)
			})
		},
	}
}

func newCommitCmd() *cobra.Command {
	var message string
	cmd := &cobra.Command{
		Use:   "commit",
		Short: "Batch git add -A && git commit for all repositories",
		Run: func(cmd *cobra.Command, args []string) {
			cfg, err := loadConfig()
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}

			if message == "" {
				fmt.Fprintln(os.Stderr, "commit message is required: use -m flag")
				os.Exit(1)
			}

			fmt.Printf("==> Committing all repositories with message: %q\n", message)
			forEachRepo(cfg, false, func(repo config.Repo) {
				out, err := gitops.Commit(repo.Path, message)
				display.OpResult(repo.Name, "commit", out, err)
			})
		},
	}
	cmd.Flags().StringVarP(&message, "message", "m", "", "commit message (required)")
	return cmd
}

func newCheckoutCmd() *cobra.Command {
	var branch string
	var force bool
	cmd := &cobra.Command{
		Use:   "checkout",
		Short: "Batch git checkout to specified branch for all repositories",
		Run: func(cmd *cobra.Command, args []string) {
			cfg, err := loadConfig()
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}

			if branch == "" {
				fmt.Fprintln(os.Stderr, "branch name is required: use -b flag")
				os.Exit(1)
			}

			fmt.Printf("==> Checking out %q in all repositories...\n", branch)
			forEachRepo(cfg, false, func(repo config.Repo) {
				if force {
					gitops.Stash(repo.Path, "gitmgr-checkout-stash")
				}
				out, err := gitops.Checkout(repo.Path, branch)
				display.OpResult(repo.Name, "checkout "+branch, out, err)
			})
		},
	}
	cmd.Flags().StringVarP(&branch, "branch", "b", "", "branch name (required)")
	cmd.Flags().BoolVarP(&force, "force", "f", false, "Stash local changes before checkout")
	return cmd
}

func newFetchCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "fetch",
		Short: "Batch git fetch --all --prune for all repositories",
		Run: func(cmd *cobra.Command, args []string) {
			cfg, err := loadConfig()
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}

			fmt.Println("==> Fetching all repositories...")
			forEachRepo(cfg, true, func(repo config.Repo) {
				sshKey := repo.GetSSHKey(cfg.DefaultSSHKey)
				out, err := gitops.Fetch(repo.Path, sshKey)
				display.OpResult(repo.Name, "fetch", out, err)
			})
		},
	}
}

func newInitCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "init",
		Short: "Create a sample gitmgr.yaml config file",
		Run: func(cmd *cobra.Command, args []string) {
			path := "gitmgr.yaml"
			if _, err := os.Stat(path); err == nil {
				fmt.Fprintf(os.Stderr, "file %s already exists\n", path)
				os.Exit(1)
			}
			if err := config.GenerateSample(path); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			fmt.Printf("Created sample config: %s\n", path)
			fmt.Println("Edit it to add your repositories, then run 'gitmgr status'")
		},
	}
}

func newBranchCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "branch",
		Short: "List local branches for all repositories",
		Run: func(cmd *cobra.Command, args []string) {
			cfg, err := loadConfig()
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}

			for _, repo := range cfg.Repos {
				branches, err := gitops.ListBranches(repo.Path)
				if err != nil {
					fmt.Printf("  FAIL [%s] %s\n", repo.Name, err)
					continue
				}
				fmt.Printf("  [%s] %v\n", repo.Name, branches)
			}
		},
	}
}
