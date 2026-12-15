package anipub

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRetryHintSeconds(t *testing.T) {
	cases := []struct {
		body string
		want time.Duration
	}{
		{body: `{"error":"Too many requests, try again in a minute"}`, want: 60 * time.Second},
		{body: `Streaming rate limit exceeded. Wait 60s.`, want: 60 * time.Second},
		{body: `try again in 30 seconds`, want: 30 * time.Second},
		{body: `try again in 2 minutes`, want: 120 * time.Second},
		{body: `ok`, want: 1 * time.Second},
	}
	for _, tc := range cases {
		got := rateLimitBackoff(0, []byte(tc.body))
		if got != tc.want {
			t.Fatalf("rateLimitBackoff(%q) = %v, want %v", tc.body, got, tc.want)
		}
	}
}

func TestFetchRawRetriesOnRateLimit(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"try again in 1 second"}`))
			return
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer server.Close()

	withAnipubTestClient(t, server.Client())
	body, err := fetchRaw(server.URL, anipubRequestOptions{})
	if err != nil {
		t.Fatalf("fetchRaw: %v", err)
	}
	if string(body) != "ok" {
		t.Fatalf("got %q", body)
	}
	if attempts != 2 {
		t.Fatalf("expected 2 attempts, got %d", attempts)
	}
}
