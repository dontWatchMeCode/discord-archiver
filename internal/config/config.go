package config

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

type Config struct {
	ListenAddr string
	Database   string
	Verbose    bool
}

func Parse() (Config, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return Config{}, fmt.Errorf("resolve home directory: %w", err)
	}

	defaultDB := filepath.Join(homeDir, ".local", "share", "discord-archiver", "archive.db")

	var cfg Config
	flag.StringVar(&cfg.ListenAddr, "listen", ":8080", "proxy listen address")
	flag.StringVar(&cfg.Database, "db", defaultDB, "sqlite database path")
	flag.BoolVar(&cfg.Verbose, "verbose", false, "enable verbose proxy logging")
	flag.Parse()

	return cfg, nil
}
