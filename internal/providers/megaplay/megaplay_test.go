package megaplay

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/wraient/curd/internal/curdhost"
)

const testEnc = "wdeBruh3qqn_i5wUNnyaPcXqidp1UWP84FfPHzGyKXAz4mAVkH6j3DueswO2yXLWn8H-XMHNvbAo5Gsg7zIcFBuQI_zsUvMGI1gKwQsPTSHQHiF55R4BopgEQ-7jebQQ4C0Gu7YhaMucopp6d3Q8yAY9b5GdsSvPGq6CUn7SHyc"

func withTestClient(t *testing.T) {
	t.Helper()
	previous := curdhost.HTTPClient
	curdhost.HTTPClient = func() *http.Client { return http.DefaultClient }
	t.Cleanup(func() { curdhost.HTTPClient = previous })
}

func TestDecryptEnc(t *testing.T) {
	got, err := DecryptEnc(testEnc)
	if err != nil {
		t.Fatalf("DecryptEnc: %v", err)
	}
	want := "https://fetch.nexabloom.top/anime/bb6d2babd7797d94d8f4a8600bc9b44e/b7d51fb7e838ee9b60dcdb34b953bc07/master.m3u8"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestDecryptEncRejectsGarbage(t *testing.T) {
	for _, enc := range []string{"", "!!!", "aGVsbG8="} {
		if _, err := DecryptEnc(enc); err == nil {
			t.Fatalf("expected error for %q", enc)
		}
	}
}

func TestResolveUsesEncAndPicksSubtitle(t *testing.T) {
	withTestClient(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/stream/mal/1/1/sub":
			_, _ = w.Write([]byte(`<div data-id="7"></div>`))
		case "/stream/getSources":
			if r.URL.Query().Get("id") != "7" {
				http.Error(w, "bad id", http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(Sources{
				Enc: testEnc,
				Tracks: []Track{
					{File: "https://cdn.example/other.vtt", Label: "French", Kind: "captions"},
					{File: "https://cdn.example/eng.vtt", Label: "English", Kind: "captions", Default: true},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	streamURL, subtitle, err := Resolve(server.URL+"/stream/mal/1/1/sub", "sub")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if !strings.HasSuffix(streamURL, "/master.m3u8") {
		t.Fatalf("unexpected stream %q", streamURL)
	}
	if subtitle != "https://cdn.example/eng.vtt" {
		t.Fatalf("unexpected subtitle %q", subtitle)
	}

	if _, _, err := Resolve(server.URL+"/stream/mal/1/1/sub", "dub"); err == nil {
		t.Fatal("expected a sub/dub mode mismatch error")
	}
}

func TestEmbedMode(t *testing.T) {
	cases := map[string]string{
		"https://megaplay.buzz/stream/mal/1/1/sub": "sub",
		"https://megaplay.buzz/stream/s-2/1/dub":   "dub",
		"https://megaplay.buzz/stream/s-2/1":       "",
	}
	for input, want := range cases {
		if got := EmbedMode(input); got != want {
			t.Fatalf("EmbedMode(%q) = %q, want %q", input, got, want)
		}
	}
}
