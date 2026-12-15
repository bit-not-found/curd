package anipub

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/wraient/curd/internal/curdhost"
)

func withAnipubServer(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/play/61967/1/sub":
			_, _ = w.Write([]byte(`<iframe src="http://` + r.Host + `/stream/mal/61967/1/sub"></iframe>`))
		case r.URL.Path == "/streaming.php":
			_, _ = w.Write([]byte(`<iframe src="http://` + r.Host + `/stream/s-2/27377/dub"></iframe>`))
		case r.URL.Path == "/stream/getSources":
			_, _ = w.Write([]byte(`{"sources":{"file":"https://cdn.example/stream.m3u8"}}`))
		case strings.HasPrefix(r.URL.Path, "/stream/"):
			_, _ = w.Write([]byte(`<div data-id="55"></div>`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	previousBase := baseURL
	baseURL = server.URL
	t.Cleanup(func() { baseURL = previousBase })
	previousClient := curdhost.HTTPClient
	curdhost.HTTPClient = func() *http.Client { return http.DefaultClient }
	t.Cleanup(func() { curdhost.HTTPClient = previousClient })
	return server
}

func TestResolveMegaplayStreamFollowsPlayPage(t *testing.T) {
	server := withAnipubServer(t)

	streamURL, _, err := resolveMegaplayStream(server.URL+"/play/61967/1/sub", "sub")
	if err != nil {
		t.Fatalf("resolveMegaplayStream: %v", err)
	}
	if streamURL != "https://cdn.example/stream.m3u8" {
		t.Fatalf("unexpected stream %q", streamURL)
	}
}

func TestResolveMegaplayStreamFollowsGogoEmbed(t *testing.T) {
	server := withAnipubServer(t)

	streamURL, _, err := resolveMegaplayStream(server.URL+"/streaming.php?id=black-clover&ep=1&type=dub", "dub")
	if err != nil {
		t.Fatalf("resolveMegaplayStream: %v", err)
	}
	if streamURL != "https://cdn.example/stream.m3u8" {
		t.Fatalf("unexpected stream %q", streamURL)
	}
}

func TestResolveMegaplayStreamRejectsModeMismatch(t *testing.T) {
	server := withAnipubServer(t)

	_, _, err := resolveMegaplayStream(server.URL+"/streaming.php?id=black-clover&ep=1&type=dub", "sub")
	if err == nil {
		t.Fatal("expected a mode mismatch error")
	}
	for _, fragment := range []string{"anipub", "sub", "dub"} {
		if !strings.Contains(err.Error(), fragment) {
			t.Fatalf("error %q does not mention %q", err, fragment)
		}
	}
}
