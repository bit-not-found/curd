package animekai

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

func withBaseURL(t *testing.T, rawURL string) {
	t.Helper()
	previous := baseURL
	baseURL = rawURL
	t.Cleanup(func() { baseURL = previous })
}

const testSearchHTML = `<div class="aitem-wrapper regular">
<div class="aitem"><div class="inner">
<a href="https://animekai.be/watch/black-clover" class="poster"><div><img src="https://cdn.example/black-clover.webp" alt="Black Clover"></div></a>
<a class="title" href="https://animekai.be/watch/black-clover" title="Black Clover" data-jp="ブラッククローバー">Black Clover</a>
<div class="info"><span class="sub">170</span><span><b>TV</b></span></div>
</div></div>
<div class="aitem"><div class="inner">
<a href="https://animekai.be/watch/black-clover-season-2" class="poster"><div><img src="https://cdn.example/bc2.webp" alt="Black Clover Season 2"></div></a>
<a class="title" href="https://animekai.be/watch/black-clover-season-2" title="Black Clover Season 2" data-jp="">Black Clover Season 2</a>
<div class="info"><span class="sub">11</span><span><b>TV</b></span></div>
</div></div>
</div>`

const testShowHTML = `<div class="eplist titles"><ul class="range">
<li><a href="https://animekai.be/watch/black-clover/ep-1" num="1" data-sub="1" data-dub="1">1</a></li>
<li><a href="https://animekai.be/watch/black-clover/ep-2" num="2" data-sub="1">2</a></li>
<li><a href="https://animekai.be/watch/black-clover/ep-3" num="3" data-dub="1">3</a></li>
</ul></div>`

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/browse":
			if got := r.URL.Query().Get("keyword"); got != "black clover" {
				http.Error(w, "missing keyword", http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(testSearchHTML))
		case r.URL.Path == "/watch/black-clover":
			_, _ = w.Write([]byte(testShowHTML))
		case r.URL.Path == "/watch/black-clover/ep/1/sources":
			_ = json.NewEncoder(w).Encode(sourcesResponse{
				Sources: map[string][]sourceEntry{
					"sub": {{ServerName: "Server 1", SourceURL: serverURL(r) + "/stream/s-2/1/sub"}},
					"dub": {{ServerName: "Server 1", SourceURL: serverURL(r) + "/stream/s-2/1/dub"}},
				},
			})
		case r.URL.Path == "/watch/black-clover/ep/2/sources":
			_ = json.NewEncoder(w).Encode(sourcesResponse{
				Sources: map[string][]sourceEntry{
					"sub": {{ServerName: "Server 1", SourceURL: serverURL(r) + "/stream/s-2/2/sub"}},
				},
			})
		case r.URL.Path == "/stream/s-2/1/sub":
			_, _ = w.Write([]byte(`<div data-id="10"></div>`))
		case r.URL.Path == "/stream/s-2/1/dub":
			_, _ = w.Write([]byte(`<div data-id="11"></div>`))
		case r.URL.Path == "/stream/getSources":
			var payload struct {
				Sources struct {
					File string `json:"file"`
				} `json:"sources"`
			}
			switch r.URL.Query().Get("id") {
			case "10":
				payload.Sources.File = serverURL(r) + "/hls/sub/master.m3u8"
			case "11":
				payload.Sources.File = serverURL(r) + "/hls/dub/master.m3u8"
			default:
				http.NotFound(w, r)
				return
			}
			_ = json.NewEncoder(w).Encode(payload)
		case strings.HasPrefix(r.URL.Path, "/hls/"):
			serveHLS(w, r)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func serverURL(r *http.Request) string {
	return "http://" + r.Host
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

func TestSearchAnimeParsesCards(t *testing.T) {
	withTestClient(t)
	server := newTestServer(t)
	withBaseURL(t, server.URL)

	options, err := searchAnime("black clover", "sub")
	if err != nil {
		t.Fatalf("searchAnime: %v", err)
	}
	if len(options) != 2 {
		t.Fatalf("got %d options, want 2", len(options))
	}
	first := options[0]
	if first.Key != "black-clover" || first.Title != "Black Clover" {
		t.Fatalf("unexpected first option %#v", first)
	}
	if first.Thumbnail != "https://cdn.example/black-clover.webp" {
		t.Fatalf("unexpected thumbnail %q", first.Thumbnail)
	}
	if !strings.Contains(first.Label, "TV") || !strings.Contains(first.Label, "170 eps") {
		t.Fatalf("unexpected label %q", first.Label)
	}
	item, ok := first.ExtraData.(SearchItem)
	if !ok || item.JapaneseTitle != "ブラッククローバー" || item.Episodes != 170 {
		t.Fatalf("unexpected extra data %#v", first.ExtraData)
	}
}

func TestEpisodesRespectPerEpisodeFlags(t *testing.T) {
	withTestClient(t)
	server := newTestServer(t)
	withBaseURL(t, server.URL)

	sub, err := episodesList("black-clover", "sub")
	if err != nil {
		t.Fatalf("sub episodes: %v", err)
	}
	if strings.Join(sub, ",") != "1,2" {
		t.Fatalf("sub episodes = %v, want [1 2]", sub)
	}
	dub, err := episodesList("black-clover", "dub")
	if err != nil {
		t.Fatalf("dub episodes: %v", err)
	}
	if strings.Join(dub, ",") != "1,3" {
		t.Fatalf("dub episodes = %v, want [1 3]", dub)
	}
}

func TestStreamsResolveRequestedMode(t *testing.T) {
	withTestClient(t)
	server := newTestServer(t)
	withBaseURL(t, server.URL)

	provider := &Provider{}
	subLinks, subHints, err := provider.GetEpisodeURLForModeWithHints(providers.PlaybackConfig{SubOrDub: "sub"}, "black-clover", 1, "sub")
	if err != nil {
		t.Fatalf("sub streams: %v", err)
	}
	if len(subLinks) != 1 || subLinks[0] != server.URL+"/hls/sub/master.m3u8" {
		t.Fatalf("sub links = %v", subLinks)
	}
	if subHints[subLinks[0]].Referrer != server.URL+"/" {
		t.Fatalf("unexpected referrer %q", subHints[subLinks[0]].Referrer)
	}

	dubLinks, _, err := provider.GetEpisodeURLForModeWithHints(providers.PlaybackConfig{SubOrDub: "dub"}, "black-clover", 1, "dub")
	if err != nil {
		t.Fatalf("dub streams: %v", err)
	}
	if len(dubLinks) != 1 || dubLinks[0] != server.URL+"/hls/dub/master.m3u8" {
		t.Fatalf("dub links = %v", dubLinks)
	}
}

func TestStreamsNameMissingMode(t *testing.T) {
	withTestClient(t)
	server := newTestServer(t)
	withBaseURL(t, server.URL)

	provider := &Provider{}
	_, _, err := provider.GetEpisodeURLForModeWithHints(providers.PlaybackConfig{SubOrDub: "dub"}, "black-clover", 2, "dub")
	if err == nil {
		t.Fatal("expected an error for a missing dub server")
	}
	for _, fragment := range []string{"animekai", "dub", "episode 2"} {
		if !strings.Contains(err.Error(), fragment) {
			t.Fatalf("error %q does not mention %q", err, fragment)
		}
	}
}
