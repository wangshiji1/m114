package sync

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"gitmgr/config"
	"gitmgr/display"
	"gitmgr/gitops"
)

type SyncTask struct {
	Config *config.Config
}

func (t *SyncTask) parseInterval() (time.Duration, error) {
	interval := t.Config.Sync.Interval
	if interval == "" {
		interval = "30m"
	}
	return time.ParseDuration(interval)
}

func (t *SyncTask) RunOnce() {
	cfg := t.Config
	fmt.Printf("[%s] ==> Running sync task...\n", time.Now().Format(time.RFC3339))

	autoStash := cfg.Sync.AutoStash || cfg.AutoStash
	resolvePolicy := cfg.Sync.ResolvePolicy
	defaultBranch := cfg.Sync.Branch
	defaultSSHKey := cfg.DefaultSSHKey

	for _, repo := range cfg.Repos {
		branch := repo.GetBranch(defaultBranch)
		sshKey := repo.GetSSHKey(defaultSSHKey)

		opts := gitops.Options{
			SSHKey:        sshKey,
			AutoStash:     autoStash,
			ResolvePolicy: resolvePolicy,
		}

		fmt.Printf("  [%s] syncing branch %q...\n", repo.Name, branch)
		out, err := gitops.PullBranch(repo.Path, branch, opts)
		display.OpResult(repo.Name, "sync "+branch, out, err)
	}

	fmt.Printf("[%s] Sync completed.\n", time.Now().Format(time.RFC3339))
}

func (t *SyncTask) RunDaemon() error {
	interval, err := t.parseInterval()
	if err != nil {
		return fmt.Errorf("invalid interval %q: %w", t.Config.Sync.Interval, err)
	}

	fmt.Printf("==> gitmgr sync daemon started\n")
	fmt.Printf("    Interval: %s\n", interval)
	fmt.Printf("    Branch:   %s\n", t.Config.Sync.Branch)
	fmt.Printf("    Policy:   %s\n", t.Config.Sync.ResolvePolicy)
	fmt.Printf("    Repos:    %d\n", len(t.Config.Repos))
	fmt.Printf("    Press Ctrl+C to stop\n\n")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	var wg sync.WaitGroup
	wg.Add(1)

	go func() {
		defer wg.Done()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		t.RunOnce()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				t.RunOnce()
			}
		}
	}()

	select {
	case sig := <-sigChan:
		fmt.Printf("\nReceived signal %s, shutting down...\n", sig)
		cancel()
	case <-ctx.Done():
	}

	wg.Wait()
	fmt.Println("Sync daemon stopped.")
	return nil
}

func Run(cfg *config.Config, daemon bool) error {
	task := &SyncTask{Config: cfg}

	if !cfg.Sync.Enabled && !daemon {
		fmt.Println("WARNING: sync is not enabled in config (sync.enabled: false), running anyway...")
	}

	if daemon {
		return task.RunDaemon()
	}

	task.RunOnce()
	return nil
}
