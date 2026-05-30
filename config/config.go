package config

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

type Repo struct {
	Name    string `yaml:"name"`
	Path    string `yaml:"path"`
	SSHKey  string `yaml:"ssh_key,omitempty"`
}

type Config struct {
	DefaultSSHKey string `yaml:"default_ssh_key,omitempty"`
	AutoStash     bool   `yaml:"auto_stash,omitempty"`
	Repos         []Repo `yaml:"repos"`
}

func (r *Repo) GetSSHKey(defaultKey string) string {
	if r.SSHKey != "" {
		return r.SSHKey
	}
	return defaultKey
}

func FindConfigFile() string {
	candidates := []string{
		"gitmgr.yaml",
		"gitmgr.yml",
		".gitmgr.yaml",
		".gitmgr.yml",
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			abs, _ := filepath.Abs(c)
			return abs
		}
	}
	home, err := os.UserHomeDir()
	if err == nil {
		for _, c := range candidates {
			p := filepath.Join(home, c)
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
	}
	return ""
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}
	cfg := &Config{}
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}
	for i := range cfg.Repos {
		if cfg.Repos[i].Name == "" {
			cfg.Repos[i].Name = filepath.Base(cfg.Repos[i].Path)
		}
		cfg.Repos[i].SSHKey = expandHome(cfg.Repos[i].SSHKey)
	}
	cfg.DefaultSSHKey = expandHome(cfg.DefaultSSHKey)
	return cfg, nil
}

func expandHome(p string) string {
	if len(p) > 1 && p[:2] == "~/" {
		home, err := os.UserHomeDir()
		if err == nil {
			return filepath.Join(home, p[2:])
		}
	}
	return p
}

func Save(path string, cfg *Config) error {
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	return os.WriteFile(path, data, 0644)
}

func GenerateSample(path string) error {
	cfg := &Config{
		DefaultSSHKey: "~/.ssh/id_rsa",
		AutoStash:     true,
		Repos: []Repo{
			{Name: "my-project", Path: "/path/to/my-project"},
		},
	}
	return Save(path, cfg)
}
