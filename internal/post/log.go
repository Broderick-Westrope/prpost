package post

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Entry is one PR that prpost has posted, so sync knows which messages to update.
type Entry struct {
	URL      string    `json:"url"`
	Channel  string    `json:"channel"`
	ThreadTS string    `json:"thread_ts,omitempty"`
	State    State     `json:"state"`
	PostedAt time.Time `json:"posted_at"`
}

// Log is the JSON file of posted PRs.
type Log struct {
	path    string
	Entries []Entry `json:"entries"`
}

// OpenLog reads the log at path. A missing file is an empty log.
func OpenLog(path string) (*Log, error) {
	log := &Log{path: path}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return log, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read log %s: %w", path, err)
	}
	if err := json.Unmarshal(data, log); err != nil {
		return nil, fmt.Errorf("decode log %s: %w", path, err)
	}
	return log, nil
}

func (l *Log) Add(entry Entry) {
	l.Entries = append(l.Entries, entry)
}

func (l *Log) Save() error {
	data, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return fmt.Errorf("encode log: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(l.path), 0o755); err != nil {
		return fmt.Errorf("create log dir: %w", err)
	}
	tmp := l.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write log %s: %w", tmp, err)
	}
	if err := os.Rename(tmp, l.path); err != nil {
		return fmt.Errorf("replace log %s: %w", l.path, err)
	}
	return nil
}
