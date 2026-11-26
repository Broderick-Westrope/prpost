// Package launchd installs a per-user launchd agent that runs a command on an
// interval, the macOS way to run something in the background while logged in.
package launchd

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"text/template"
	"time"
)

type Agent struct {
	Label    string
	Args     []string
	Path     string
	Interval time.Duration
	LogPath  string
}

var plistTemplate = template.Must(template.New("plist").Funcs(template.FuncMap{"xml": escape}).Parse(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>{{xml .Label}}</string>
	<key>ProgramArguments</key>
	<array>
{{- range .Args}}
		<string>{{xml .}}</string>
{{- end}}
	</array>
	<key>EnvironmentVariables</key>
	<dict>
		<key>PATH</key>
		<string>{{xml .Path}}</string>
	</dict>
	<key>StartInterval</key>
	<integer>{{.Seconds}}</integer>
	<key>RunAtLoad</key>
	<true/>
	<key>ProcessType</key>
	<string>Background</string>
	<key>StandardOutPath</key>
	<string>{{xml .LogPath}}</string>
	<key>StandardErrorPath</key>
	<string>{{xml .LogPath}}</string>
</dict>
</plist>
`))

func escape(s string) (string, error) {
	var buf strings.Builder
	if err := xml.EscapeText(&buf, []byte(s)); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// Plist renders the agent's property list.
func (a Agent) Plist() ([]byte, error) {
	if a.Interval < time.Minute {
		return nil, fmt.Errorf("interval %s is under a minute", a.Interval)
	}
	var buf bytes.Buffer
	err := plistTemplate.Execute(&buf, struct {
		Agent
		Seconds int
	}{a, int(a.Interval.Seconds())})
	if err != nil {
		return nil, fmt.Errorf("render plist: %w", err)
	}
	return buf.Bytes(), nil
}

// PlistPath is where launchd looks for the current user's agents.
func PlistPath(label string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find home dir: %w", err)
	}
	return filepath.Join(home, "Library", "LaunchAgents", label+".plist"), nil
}

// Install writes the plist and (re)loads the agent, so installing again
// picks up a new binary path or interval.
func Install(agent Agent) (string, error) {
	plist, err := agent.Plist()
	if err != nil {
		return "", err
	}
	path, err := PlistPath(agent.Label)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(agent.LogPath), 0o755); err != nil {
		return "", fmt.Errorf("create log dir: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", fmt.Errorf("create LaunchAgents dir: %w", err)
	}
	if err := os.WriteFile(path, plist, 0o644); err != nil {
		return "", fmt.Errorf("write plist %s: %w", path, err)
	}
	_ = launchctl("bootout", domain()+"/"+agent.Label)
	if err := launchctl("bootstrap", domain(), path); err != nil {
		return "", err
	}
	return path, nil
}

// Uninstall unloads the agent and deletes its plist. A missing agent is not
// an error.
func Uninstall(label string) (string, error) {
	path, err := PlistPath(label)
	if err != nil {
		return "", err
	}
	_ = launchctl("bootout", domain()+"/"+label)
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("remove plist %s: %w", path, err)
	}
	return path, nil
}

func domain() string {
	return fmt.Sprintf("gui/%d", os.Getuid())
}

func launchctl(args ...string) error {
	out, err := exec.Command("launchctl", args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("launchctl %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}
