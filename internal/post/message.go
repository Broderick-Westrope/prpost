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

// Emoji is the Slack emoji name, without colons, that marks a PR in this state.
func (s State) Emoji() string {
	switch s {
	case StateMerged:
		return "merged"
	case StateClosed:
		return "pr-closed"
	default:
		return "new-pull-request"
	}
}

type Line struct {
	URL     string
	State   State
	Summary string
}

func (l Line) String() string {
	return strings.TrimSpace(fmt.Sprintf(":%s: <%s|PR> %s", l.State.Emoji(), l.URL, l.Summary))
}

// Text renders a single PR as one line. Several PRs get the heading on its
// own line followed by one line per PR.
func Text(heading string, lines []Line) string {
	rendered := make([]string, 0, len(lines)+1)
	if heading = strings.TrimSpace(heading); heading != "" {
		rendered = append(rendered, heading)
	}
	for _, line := range lines {
		rendered = append(rendered, line.String())
	}
	return strings.Join(rendered, "\n")
}
