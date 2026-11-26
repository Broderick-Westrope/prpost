package launchd_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Broderick-Westrope/prpost/internal/launchd"
)

func TestPlistIsValidAndEscaped(t *testing.T) {
	agent := launchd.Agent{
		Label:    "dev.example.test",
		Args:     []string{"/Users/me/Application Support/bin/prpost", "sync"},
		Path:     "/usr/bin:/odd&<dir>",
		Interval: 15 * time.Minute,
		LogPath:  "/tmp/sync.log",
	}
	plist, err := agent.Plist()
	require.NoError(t, err)
	require.Contains(t, string(plist), "<integer>900</integer>")
	require.Contains(t, string(plist), "/odd&amp;&lt;dir&gt;")

	if runtime.GOOS != "darwin" {
		return
	}
	path := filepath.Join(t.TempDir(), "agent.plist")
	require.NoError(t, os.WriteFile(path, plist, 0o644))
	out, err := exec.Command("plutil", "-lint", path).CombinedOutput()
	require.NoError(t, err, string(out))
}

func TestPlistRejectsSubMinuteInterval(t *testing.T) {
	_, err := launchd.Agent{Label: "x", Args: []string{"x"}, Interval: time.Second}.Plist()
	require.ErrorContains(t, err, "under a minute")
}
