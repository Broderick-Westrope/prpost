package post

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// Target is where a post goes: a channel, or a thread in it when ThreadTS is set.
type Target struct {
	Channel  string
	ThreadTS string
}

var ErrNotPermalink = errors.New("not a Slack message permalink")

// ParseThread reads a Slack message permalink, such as
// https://example.slack.com/archives/C0123456789/p1700000000123456, as the thread
// that message starts. A permalink to a reply carries thread_ts, which names
// the thread's parent.
func ParseThread(permalink string) (Target, error) {
	parsed, err := url.Parse(strings.TrimSpace(permalink))
	if err != nil {
		return Target{}, fmt.Errorf("parse permalink %q: %w", permalink, err)
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) != 3 || parts[0] != "archives" || !strings.HasPrefix(parts[2], "p") {
		return Target{}, fmt.Errorf("%q: %w", permalink, ErrNotPermalink)
	}
	if threadTS := parsed.Query().Get("thread_ts"); threadTS != "" {
		return Target{Channel: parts[1], ThreadTS: threadTS}, nil
	}
	digits := strings.TrimPrefix(parts[2], "p")
	if len(digits) <= 6 {
		return Target{}, fmt.Errorf("%q: %w", permalink, ErrNotPermalink)
	}
	return Target{Channel: parts[1], ThreadTS: digits[:len(digits)-6] + "." + digits[len(digits)-6:]}, nil
}
