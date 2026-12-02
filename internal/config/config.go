package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const DefaultConfigFile = ".nesterdr.json"

// SourcesConfig specifies optional explicit paths to migrations and entity models.
type SourcesConfig struct {
	Migrations string `json:"migrations,omitempty"`
	Entities   string `json:"entities,omitempty"`
}

// OutputConfig specifies output directory and diagram formats.
type OutputConfig struct {
	Directory string   `json:"directory"`
	Formats   []string `json:"formats"`
}

// DatabaseConfig holds optional read-only connection settings for Phase 3 introspection.
type DatabaseConfig struct {
	Dialect  string `json:"dialect,omitempty"`
	Host     string `json:"host,omitempty"`
	Port     int    `json:"port,omitempty"`
	Database string `json:"database,omitempty"`
	Username string `json:"username,omitempty"`
	SSLMode  string `json:"sslMode,omitempty"`
}

// Config is the root configuration structure persisted in .nesterdr.json.
type Config struct {
	Framework string          `json:"framework"`
	ORM       string          `json:"orm"`
	Dialect   string          `json:"dialect,omitempty"`
	Sources   SourcesConfig   `json:"sources"`
	Output    OutputConfig    `json:"output"`
	Include   []string        `json:"include,omitempty"`
	Exclude   []string        `json:"exclude,omitempty"`
	Database  *DatabaseConfig `json:"database,omitempty"`
}

// Default returns a baseline configuration for NestJS + Sequelize projects.
func Default() *Config {
	return &Config{
		Framework: "nestjs",
		ORM:       "sequelize",
		Dialect:   "postgres",
		Sources: SourcesConfig{
			Migrations: "",
			Entities:   "",
		},
		Output: OutputConfig{
			Directory: "./docs/erd",
			Formats:   []string{"mermaid", "dbml"},
		},
		Exclude: []string{"node_modules", "dist", "build", ".git", "coverage"},
	}
}

// Load reads configuration from explicitPath if provided, or .nesterdr.json in rootDir if present.
// When no config file exists and explicitPath is empty, Default() and found=false are returned.
func Load(rootDir, explicitPath string) (*Config, bool, error) {
	cfg := Default()
	path := explicitPath
	if path == "" {
		path = filepath.Join(rootDir, DefaultConfigFile)
	} else if !filepath.IsAbs(path) {
		path = filepath.Join(rootDir, path)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) && explicitPath == "" {
			return cfg, false, nil
		}
		return nil, false, fmt.Errorf("failed to read config file %s: %w", path, err)
	}

	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, true, fmt.Errorf("invalid JSON in config file %s: %w", path, err)
	}

	if cfg.Framework == "" {
		cfg.Framework = "nestjs"
	}
	if cfg.ORM == "" {
		cfg.ORM = "sequelize"
	}
	if cfg.Output.Directory == "" {
		cfg.Output.Directory = "./docs/erd"
	}
	if len(cfg.Output.Formats) == 0 {
		cfg.Output.Formats = []string{"mermaid", "dbml"}
	}
	if len(cfg.Exclude) == 0 {
		cfg.Exclude = []string{"node_modules", "dist", "build", ".git", "coverage"}
	}

	return cfg, true, nil
}

// Save writes cfg formatted as indented JSON to targetPath.
func Save(targetPath string, cfg *Config) error {
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(targetPath, data, 0o644); err != nil {
		return fmt.Errorf("write config file %s: %w", targetPath, err)
	}
	return nil
}
