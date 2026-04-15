package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"gopkg.in/yaml.v3"
)

// Action is one binding. Exactly one of Keys or Shell should be set.
type Action struct {
	Keys  []string `yaml:"keys,omitempty"`
	Shell string   `yaml:"shell,omitempty"`
}

// Config is the on-disk YAML config.
type Config struct {
	Sensitivity        float64 `yaml:"sensitivity"`         // g, peak threshold
	LateralThreshold   float64 `yaml:"lateral_threshold"`   // g·samples, min |xImpulse|
	CooldownMs         int     `yaml:"cooldown_ms"`         // ms between fires
	IntegrateMs        int     `yaml:"integrate_ms"`        // ms integration window
	FlipX              bool    `yaml:"flip_x"`              // swap L/R if calibration says so
	Verbose            bool    `yaml:"verbose"`             // log all events
	IgnoreCenter       bool    `yaml:"ignore_center"`       // only fire on side taps

	Left   *Action `yaml:"left,omitempty"`
	Right  *Action `yaml:"right,omitempty"`
	Center *Action `yaml:"center,omitempty"`
}

func defaultConfig() *Config {
	return &Config{
		Sensitivity:      0.18,
		LateralThreshold: 0.05,
		CooldownMs:       450,
		IntegrateMs:      150,
		FlipX:            false,
		Verbose:          false,
		IgnoreCenter:     true,
		Left:             &Action{Keys: []string{"cmd", "left"}},
		Right:            &Action{Keys: []string{"cmd", "right"}},
	}
}

// LoadConfig loads YAML from `path`. If `path` is empty, it checks the default
// locations. If none exist, defaults are returned.
func LoadConfig(path string) (*Config, error) {
	if path == "" {
		for _, p := range defaultPaths() {
			if _, err := os.Stat(p); err == nil {
				path = p
				break
			}
		}
	}
	if path == "" {
		return defaultConfig(), nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	cfg := defaultConfig()
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return cfg, nil
}

func defaultPaths() []string {
	var paths []string
	if home, err := os.UserHomeDir(); err == nil {
		paths = append(paths,
			filepath.Join(home, ".config", "knocker", "config.yaml"),
			filepath.Join(home, ".knocker.yaml"),
		)
	}
	paths = append(paths, "/etc/knocker/config.yaml")
	return paths
}

func (c *Config) Cooldown() time.Duration {
	return time.Duration(c.CooldownMs) * time.Millisecond
}
