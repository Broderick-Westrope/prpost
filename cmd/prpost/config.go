package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/Broderick-Westrope/prpost/internal/post"
)

type channel struct {
	Name string `json:"name"`
	ID   string `json:"id"`
}

type config struct {
	Channels []channel   `json:"channels"`
	Emoji    post.Emojis `json:"emoji"`
	Accounts []string    `json:"accounts"`
}

func configDir() string {
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		return filepath.Join(dir, "prpost")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "prpost")
}

func logPath() string {
	if dir := os.Getenv("XDG_STATE_HOME"); dir != "" {
		return filepath.Join(dir, "prpost", "log.json")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "state", "prpost", "log.json")
}

// loadConfig reads the favourite channels. Without a config file the picker
// still offers a thread permalink or a pasted channel ID.
func loadConfig() (config, error) {
	path := filepath.Join(configDir(), "config.json")
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return config{}, nil
	}
	if err != nil {
		return config{}, fmt.Errorf("read config %s: %w", path, err)
	}
	var cfg config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return config{}, fmt.Errorf("decode config %s: %w", path, err)
	}
	return cfg, nil
}
