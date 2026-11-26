package zap_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Broderick-Westrope/prpost/internal/zap"
)

func TestClientSendsActionWithPayload(t *testing.T) {
	var got map[string]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = nil
		require.NoError(t, json.NewDecoder(r.Body).Decode(&got))
	}))
	defer server.Close()
	client := zap.Client{URL: server.URL}

	require.NoError(t, client.Post(t.Context(), zap.Post{Channel: "C1", ThreadTS: "1.2", Text: "hi"}))
	require.Equal(t, map[string]string{"action": "post", "channel": "C1", "thread_ts": "1.2", "text": "hi"}, got)

	require.NoError(t, client.Update(t.Context(), zap.Update{PRURL: "https://github.com/o/r/pull/1", Emoji: "merged"}))
	require.Equal(t, map[string]string{"action": "update", "pr_url": "https://github.com/o/r/pull/1", "emoji": "merged"}, got)
}

func TestClientReportsHookFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "zap is off", http.StatusGone)
	}))
	defer server.Close()

	err := zap.Client{URL: server.URL}.Post(t.Context(), zap.Post{Channel: "C1", Text: "hi"})
	require.ErrorContains(t, err, "410 Gone: zap is off")
}
