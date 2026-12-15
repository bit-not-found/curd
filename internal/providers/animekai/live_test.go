package animekai

import (
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/wraient/curd/internal/curdhost"
	"github.com/wraient/curd/internal/providers"
	"github.com/wraient/curd/internal/providers/hlsverify"
)

// Run with:
//
//	CURD_LIVE_ANIMEKAI=1 go test ./internal/providers/animekai -run TestLiveAnimekaiProviderFlow -v -count=1 -timeout 10m
func TestLiveAnimekaiProviderFlow(t *testing.T) {
	if os.Getenv("CURD_LIVE_ANIMEKAI") == "" {
		t.Skip("set CURD_LIVE_ANIMEKAI=1 to run the live animekai flow")
	}
	previousClient := curdhost.HTTPClient
	previousLog := curdhost.Log
	curdhost.HTTPClient = func() *http.Client { return http.DefaultClient }
	curdhost.Log = func(string) {}
	t.Cleanup(func() { curdhost.HTTPClient = previousClient; curdhost.Log = previousLog })

	provider := &Provider{}
	options, err := provider.SearchAnime("frieren", "sub")
	if err != nil || len(options) == 0 {
		t.Fatalf("search: results=%d err=%v", len(options), err)
	}
	var showID string
	for _, option := range options {
		if strings.Contains(strings.ToLower(option.Title), "frieren") {
			showID = option.Key
			break
		}
	}
	if showID == "" {
		t.Fatalf("Frieren not found in %#v", options)
	}

	for _, mode := range []string{"sub", "dub"} {
		episodes, err := provider.EpisodesList(showID, mode)
		if err != nil || len(episodes) == 0 {
			t.Fatalf("episodes %s: n=%d err=%v", mode, len(episodes), err)
		}
		links, hints, err := provider.GetEpisodeURLForModeWithHints(providers.PlaybackConfig{SubOrDub: mode, SubStyle: "soft"}, showID, 1, mode)
		if err != nil || len(links) == 0 {
			t.Fatalf("streams %s: n=%d err=%v", mode, len(links), err)
		}
		hint := hints[links[0]]
		if err := hlsverify.Validate(links[0], hlsverify.Options{Referer: hint.Referrer, UserAgent: userAgent}); err != nil {
			t.Fatalf("playlist %s: %v", mode, err)
		}
		t.Logf("%s: %d episodes, stream ok subtitle=%q", mode, len(episodes), hint.Subtitle)
	}
}
