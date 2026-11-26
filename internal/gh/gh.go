// Package gh reads pull requests through the gh CLI, so prpost reuses its auth.
package gh

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"

	"github.com/Broderick-Westrope/prpost/internal/post"
)

type PR struct {
	URL   string     `json:"url"`
	Title string     `json:"title"`
	State post.State `json:"state"`
}

// View looks up a PR by URL, number or branch. An empty ref means the
// current branch's PR.
func View(ctx context.Context, ref string) (PR, error) {
	args := []string{"pr", "view"}
	if ref != "" {
		args = append(args, ref)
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
	return pr, nil
}
