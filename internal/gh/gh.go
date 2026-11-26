// Package gh reads pull requests through the gh CLI, so prpost reuses its auth.
package gh

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/Broderick-Westrope/prpost/internal/post"
)

type PR struct {
	URL   string     `json:"url"`
	Title string     `json:"title"`
	State post.State `json:"state"`
	Repo  string     `json:"-"`
	// UpdatedAt is only set by Recent.
	UpdatedAt time.Time `json:"-"`
}

// View looks up a PR by URL, number or branch. An empty ref means the
// current branch's PR. A URL also passes its repo as --repo, because Brodie's
// gh wrapper picks the work or personal account from --repo or the current
// directory, never from a URL.
func View(ctx context.Context, ref string) (PR, error) {
	args := []string{"pr", "view"}
	if ref != "" {
		args = append(args, ref)
	}
	if repo := repoOf(ref); repo != "" {
		args = append(args, "--repo", repo)
	}
	args = append(args, "--json", "url,title,state")
	cmd := exec.CommandContext(ctx, "gh", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return PR{}, fmt.Errorf("gh pr view %s: %w: %s", ref, err, strings.TrimSpace(stderr.String()))
	}
	var pr PR
	if err := json.Unmarshal(out, &pr); err != nil {
		return PR{}, fmt.Errorf("decode gh pr view %s: %w", ref, err)
	}
	pr.Repo = repoOf(pr.URL)
	return pr, nil
}

// Recent lists the account's open PRs and those merged since the given
// time, most recently updated first, across every repo. An empty account
// means whichever account gh picks for the current directory; otherwise it
// is passed as GH_ACCOUNT, which Brodie's gh wrapper uses to choose a token.
func Recent(ctx context.Context, account string, mergedSince time.Time) ([]PR, error) {
	cmd := exec.CommandContext(ctx, "gh", "search", "prs", "--author", "@me", "--sort", "updated",
		"--limit", "40", "--json", "url,title,state,repository,closedAt,updatedAt")
	if account != "" {
		cmd.Env = append(os.Environ(), "GH_ACCOUNT="+account)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("gh search prs as %q: %w: %s", account, err, strings.TrimSpace(stderr.String()))
	}
	var results []struct {
		URL        string    `json:"url"`
		Title      string    `json:"title"`
		State      string    `json:"state"`
		ClosedAt   time.Time `json:"closedAt"`
		UpdatedAt  time.Time `json:"updatedAt"`
		Repository struct {
			NameWithOwner string `json:"nameWithOwner"`
		} `json:"repository"`
	}
	if err := json.Unmarshal(out, &results); err != nil {
		return nil, fmt.Errorf("decode gh search prs as %q: %w", account, err)
	}
	prs := make([]PR, 0, len(results))
	for _, result := range results {
		state := post.State(strings.ToUpper(result.State))
		if state == post.StateClosed || (state == post.StateMerged && result.ClosedAt.Before(mergedSince)) {
			continue
		}
		prs = append(prs, PR{URL: result.URL, Title: result.Title, State: state, Repo: result.Repository.NameWithOwner, UpdatedAt: result.UpdatedAt})
	}
	return prs, nil
}

func repoOf(ref string) string {
	parsed, err := url.Parse(ref)
	if err != nil || parsed.Host != "github.com" {
		return ""
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) < 4 || parts[2] != "pull" {
		return ""
	}
	return parts[0] + "/" + parts[1]
}
