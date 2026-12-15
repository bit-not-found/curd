package hianimes

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/wraient/curd/internal/curdhost"
	"github.com/wraient/curd/internal/providers"
)

func withTestClient(t *testing.T) {
	t.Helper()
	previous := curdhost.HTTPClient
	curdhost.HTTPClient = func() *http.Client { return http.DefaultClient }
	t.Cleanup(func() { curdhost.HTTPClient = previous })
}

func withEndpoints(t *testing.T, serverURL string) {
	t.Helper()
	prevBase, prevAPI := baseURL, apiBase
	baseURL = serverURL
	apiBase = serverURL + "/api"
	t.Cleanup(func() { baseURL, apiBase = prevBase, prevAPI })
}

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/hls/") {
			serveHLS(w, r)
			return
		}
		switch r.URL.Path {
		case "/api/search":
			if r.Method != http.MethodPost {
				http.Error(w, "expected POST", http.StatusBadRequest)
				return
			}
			var payload map[string]string
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || payload["title"] != "black clover" {
				http.Error(w, "missing title", http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`[{"title":"Black Clover","English":"Black Clover","Japanese":"ブラッククローバー","slugs":["a0","a1","a2","a3","a4","a5","a6","a7","a8","a9","black-clover-main"],"mal_id":34572,"totalEpisodes":"170","image":"https://cdn.example/bc.webp","Type":"TV","Aired":"2017-10-03"}]`))
		case "/api/anime/black-clover-main":
			_, _ = w.Write([]byte(`{"anime":{"_id":"abc123","title":"Black Clover","mal_id":34572,"totalEpisodes":2,"totalSubbed":2,"totalDubbed":2}}`))
		case "/api/episodes/abc123":
			if r.URL.Query().Get("start") != "1" || r.URL.Query().Get("end") != "2" {
				http.Error(w, "missing range", http.StatusBadRequest)
				return
			}
			host := "http://" + r.Host
			payload := episodesResponse{Total: 2, Episodes: []episodeItem{
				{EpisodeNumber: 1, Link: episodeLink{Sub: []string{host + "/stream/mal/34572/1/sub"}, Dub: []string{host + "/stream/mal/34572/1/dub"}}},
				{EpisodeNumber: 2, Link: episodeLink{Sub: []string{host + "/stream/mal/34572/2/sub"}}},
			}}
			_ = json.NewEncoder(w).Encode(payload)
		case "/stream/mal/34572/1/sub":
			_, _ = w.Write([]byte(`<div data-id="21"></div>`))
		case "/stream/mal/34572/1/dub":
			_, _ = w.Write([]byte(`<div data-id="22"></div>`))
		case "/stream/getSources":
			var payload struct {
				Sources struct {
					File string `json:"file"`
				} `json:"sources"`
			}
			switch r.URL.Query().Get("id") {
			case "21":
				payload.Sources.File = "http://" + r.Host + "/hls/sub/master.m3u8"
			case "22":
				payload.Sources.File = "http://" + r.Host + "/hls/dub/master.m3u8"
			default:
				http.NotFound(w, r)
				return
			}
			_ = json.NewEncoder(w).Encode(payload)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

// serveHLS answers master/media/segment requests under /hls/<mode>/ so
// hlsverify.Validate can inspect a real playlist and one decodable segment.
func serveHLS(w http.ResponseWriter, r *http.Request) {
	switch {
	case strings.HasSuffix(r.URL.Path, "/master.m3u8"):
		_, _ = w.Write([]byte("#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=1\nmedia.m3u8\n"))
	case strings.HasSuffix(r.URL.Path, "/media.m3u8"):
		_, _ = w.Write([]byte("#EXTM3U\n#EXTINF:10.0,\nseg-1.ts\n"))
	case strings.HasSuffix(r.URL.Path, "/seg-1.ts"):
		_, _ = w.Write([]byte("\x47\x40\x00\x10\x02\x42\xf0\x25"))
	default:
		http.NotFound(w, r)
	}
}

func TestSearchAnimeExposesMetadata(t *testing.T) {
	withTestClient(t)
	server := newTestServer(t)
	withEndpoints(t, server.URL)

	options, err := searchAnime("black clover", "sub")
	if err != nil {
		t.Fatalf("searchAnime: %v", err)
	}
	if len(options) != 1 {
		t.Fatalf("got %d options, want 1", len(options))
	}
	option := options[0]
	if option.Key != "black-clover-main" {
		t.Fatalf("unexpected key %q", option.Key)
	}
	item, ok := option.ExtraData.(SearchItem)
	if !ok || item.MalID != 34572 || item.Episodes != 170 || item.JapaneseTitle == "" {
		t.Fatalf("unexpected extra data %#v", option.ExtraData)
	}
	if !strings.Contains(option.Label, "TV") || !strings.Contains(option.Label, "2017") || !strings.Contains(option.Label, "170 eps") {
		t.Fatalf("unexpected label %q", option.Label)
	}
}

func TestEpisodesAndStreamsHonorMode(t *testing.T) {
	withTestClient(t)
	server := newTestServer(t)
	withEndpoints(t, server.URL)

	sub, err := episodesList("black-clover-main", "sub")
	if err != nil {
		t.Fatalf("sub episodes: %v", err)
	}
	if strings.Join(sub, ",") != "1,2" {
		t.Fatalf("sub episodes = %v", sub)
	}
	dub, err := episodesList("black-clover-main", "dub")
	if err != nil {
		t.Fatalf("dub episodes: %v", err)
	}
	if strings.Join(dub, ",") != "1" {
		t.Fatalf("dub episodes = %v", dub)
	}

	provider := &Provider{}
	subLinks, subHints, err := provider.GetEpisodeURLForModeWithHints(providers.PlaybackConfig{SubOrDub: "sub"}, "black-clover-main", 1, "sub")
	if err != nil {
		t.Fatalf("sub stream: %v", err)
	}
	if len(subLinks) != 1 || subLinks[0] != server.URL+"/hls/sub/master.m3u8" {
		t.Fatalf("sub links = %v", subLinks)
	}
	if subHints[subLinks[0]].Referrer != server.URL+"/" {
		t.Fatalf("unexpected referrer %q", subHints[subLinks[0]].Referrer)
	}

	dubLinks, _, err := provider.GetEpisodeURLForModeWithHints(providers.PlaybackConfig{SubOrDub: "dub"}, "black-clover-main", 1, "dub")
	if err != nil {
		t.Fatalf("dub stream: %v", err)
	}
	if len(dubLinks) != 1 || dubLinks[0] != server.URL+"/hls/dub/master.m3u8" {
		t.Fatalf("dub links = %v", dubLinks)
	}
}

func TestStreamNamesMissingMode(t *testing.T) {
	withTestClient(t)
	server := newTestServer(t)
	withEndpoints(t, server.URL)

	provider := &Provider{}
	_, _, err := provider.GetEpisodeURLForModeWithHints(providers.PlaybackConfig{SubOrDub: "dub"}, "black-clover-main", 2, "dub")
	// Episodes 2 only has a sub link, so a dub request must name the gap.

	if err == nil {
		t.Fatal("expected an error for a missing dub link")
	}
	for _, fragment := range []string{"hianimes", "dub", "episode 2"} {
		if !strings.Contains(err.Error(), fragment) {
			t.Fatalf("error %q does not mention %q", err, fragment)
		}
	}
}
