package post_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Broderick-Westrope/prpost/internal/post"
)

func TestText(t *testing.T) {
	custom := post.Emojis{Open: "new-pull-request", Merged: "merged", Closed: "pr-closed"}
	tests := map[string]struct {
		heading string
		lines   []post.Line
		emojis  post.Emojis
		want    string
	}{
		"one open PR with default emoji": {
			lines: []post.Line{{URL: "https://github.com/o/r/pull/1", State: post.StateOpen, Summary: "fix the thing"}},
			want:  ":large_green_circle: <https://github.com/o/r/pull/1|PR> fix the thing",
		},
		"several PRs under a heading with custom emoji": {
			heading: "Retry failed webhooks:",
			emojis:  custom,
			lines: []post.Line{
				{URL: "https://github.com/o/a/pull/67", State: post.StateMerged, Summary: "api"},
				{URL: "https://github.com/o/b/pull/261", State: post.StateClosed, Summary: "worker"},
			},
			want: "Retry failed webhooks:\n" +
				":merged: <https://github.com/o/a/pull/67|PR> api\n" +
				":pr-closed: <https://github.com/o/b/pull/261|PR> worker",
		},
		"names given with colons and gaps filled from defaults": {
			emojis: post.Emojis{Open: ":rocket:"},
			lines: []post.Line{
				{URL: "https://github.com/o/r/pull/1", State: post.StateOpen, Summary: "a"},
				{URL: "https://github.com/o/r/pull/2", State: post.StateMerged, Summary: "b"},
			},
			want: ":rocket: <https://github.com/o/r/pull/1|PR> a\n" +
				":large_purple_circle: <https://github.com/o/r/pull/2|PR> b",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, tc.want, post.Text(tc.heading, tc.lines, tc.emojis))
		})
	}
}

func TestParseThread(t *testing.T) {
	tests := map[string]struct {
		permalink string
		want      post.Target
		wantErr   error
	}{
		"top-level message": {
			permalink: "https://example.slack.com/archives/C0123456789/p1700000000123456",
			want:      post.Target{Channel: "C0123456789", ThreadTS: "1700000000.123456"},
		},
		"reply links to its parent": {
			permalink: "https://x.slack.com/archives/C1/p1700000999000001?thread_ts=1700000000.123456&cid=C1",
			want:      post.Target{Channel: "C1", ThreadTS: "1700000000.123456"},
		},
		"channel link": {
			permalink: "https://x.slack.com/archives/C1",
			wantErr:   post.ErrNotPermalink,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := post.ParseThread(tc.permalink)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.want, got)
		})
	}
}

func TestLogRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "log.json")

	log, err := post.OpenLog(path)
	require.NoError(t, err)
	require.Empty(t, log.Entries)

	entry := post.Entry{URL: "https://github.com/o/r/pull/1", Channel: "C1", State: post.StateOpen, PostedAt: time.Date(2026, 11, 26, 15, 0, 0, 0, time.UTC)}
	log.Add(entry)
	require.NoError(t, log.Save())

	reopened, err := post.OpenLog(path)
	require.NoError(t, err)
	require.Equal(t, []post.Entry{entry}, reopened.Entries)
}
