package gh_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Broderick-Westrope/prpost/internal/gh"
	"github.com/Broderick-Westrope/prpost/internal/post"
)

// fakeGH puts a gh on PATH that records its GH_ACCOUNT and prints output.
func fakeGH(t *testing.T, output string) (accountFile string) {
	t.Helper()
	dir := t.TempDir()
	accountFile = filepath.Join(dir, "account")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "out.json"), []byte(output), 0o644))
	script := "#!/bin/sh\nprintf '%s' \"$GH_ACCOUNT\" > '" + accountFile + "'\ncat '" + filepath.Join(dir, "out.json") + "'\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "gh"), []byte(script), 0o755))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return accountFile
}

func TestRecentKeepsOpenAndRecentlyEndedPRs(t *testing.T) {
	accountFile := fakeGH(t, `[
		{"url":"https://github.com/o/a/pull/1","title":"open one","state":"open","closedAt":"0001-01-01T00:00:00Z","repository":{"nameWithOwner":"o/a"}},
		{"url":"https://github.com/o/b/pull/2","title":"merged today","state":"merged","closedAt":"2026-11-26T05:00:00Z","repository":{"nameWithOwner":"o/b"}},
		{"url":"https://github.com/o/b/pull/3","title":"merged last week","state":"merged","closedAt":"2026-11-19T05:00:00Z","repository":{"nameWithOwner":"o/b"}},
		{"url":"https://github.com/o/c/pull/4","title":"closed today","state":"closed","closedAt":"2026-11-26T05:00:00Z","repository":{"nameWithOwner":"o/c"}},
		{"url":"https://github.com/o/c/pull/5","title":"closed last week","state":"closed","closedAt":"2026-11-19T05:00:00Z","repository":{"nameWithOwner":"o/c"}}
	]`)

	prs, err := gh.Recent(t.Context(), "work-login", time.Date(2026, 11, 23, 0, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	require.Equal(t, []gh.PR{
		{URL: "https://github.com/o/a/pull/1", Title: "open one", State: post.StateOpen, Repo: "o/a"},
		{URL: "https://github.com/o/b/pull/2", Title: "merged today", State: post.StateMerged, Repo: "o/b"},
		{URL: "https://github.com/o/c/pull/4", Title: "closed today", State: post.StateClosed, Repo: "o/c"},
	}, prs)

	account, err := os.ReadFile(accountFile)
	require.NoError(t, err)
	require.Equal(t, "work-login", string(account))
}
