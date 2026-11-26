// Package post builds the Slack text for a PR post and records what was posted.
package post

import (
	"fmt"
	"strings"
)

type State string

const (
	StateOpen   State = "OPEN"
	StateMerged State = "MERGED"
	StateClosed State = "CLOSED"
)

// Emojis are the Slack emoji names, without colons, that mark a PR's state.
type Emojis struct {
	Open   string `json:"open"`
	Merged string `json:"merged"`
	Closed string `json:"closed"`
}

// DefaultEmojis are built into every Slack workspace and follow GitHub's colours.
var DefaultEmojis = Emojis{Open: "large_green_circle", Merged: "large_purple_circle", Closed: "red_circle"}

// For returns the emoji for state, using the default for any name left empty.
func (e Emojis) For(state State) string {
	var name, fallback string
	switch state {
	case StateMerged:
		name, fallback = e.Merged, DefaultEmojis.Merged
	case StateClosed:
		name, fallback = e.Closed, DefaultEmojis.Closed
	default:
		name, fallback = e.Open, DefaultEmojis.Open
	}
	if name = strings.Trim(name, ": "); name != "" {
		return name
	}
	return fallback
}

type Line struct {
	URL     string
	State   State
	Summary string
}

// Text renders a single PR as one line. Several PRs get the heading on its
// own line followed by one line per PR.
func Text(heading string, lines []Line, emojis Emojis) string {
	rendered := make([]string, 0, len(lines)+1)
	if heading = strings.TrimSpace(heading); heading != "" {
		rendered = append(rendered, heading)
	}
	for _, line := range lines {
		rendered = append(rendered, strings.TrimSpace(fmt.Sprintf(":%s: <%s|PR> %s", emojis.For(line.State), line.URL, line.Summary)))
	}
	return strings.Join(rendered, "\n")
}
