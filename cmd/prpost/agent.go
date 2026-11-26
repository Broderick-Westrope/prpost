package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/urfave/cli/v3"

	"github.com/Broderick-Westrope/prpost/internal/launchd"
)

const agentLabel = "dev.broderick-westrope.prpost.sync"

func runInstall(_ context.Context, cmd *cli.Command) error {
	if runtime.GOOS != "darwin" {
		return errors.New("install needs macOS launchd; elsewhere, schedule `prpost sync` with cron or a systemd timer")
	}
	// The agent can't see this shell's PRPOST_HOOK_URL, so it needs the keychain.
	if _, err := keychainHookURL(); err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return fmt.Errorf("find prpost binary: %w", err)
	}
	if self, err = filepath.EvalSymlinks(self); err != nil {
		return fmt.Errorf("resolve prpost binary: %w", err)
	}
	logFile := filepath.Join(filepath.Dir(logPath()), "sync.log")
	path, err := launchd.Install(launchd.Agent{
		Label:    agentLabel,
		Args:     []string{self, "sync"},
		Path:     os.Getenv("PATH"),
		Interval: cmd.Duration("every"),
		LogPath:  logFile,
	})
	if err != nil {
		return err
	}
	fmt.Printf("syncing every %s with %s\nagent: %s\nlog: %s\n", cmd.Duration("every"), self, path, logFile)
	return nil
}

func runUninstall(context.Context, *cli.Command) error {
	path, err := launchd.Uninstall(agentLabel)
	if err != nil {
		return err
	}
	fmt.Printf("removed %s\n", path)
	return nil
}
