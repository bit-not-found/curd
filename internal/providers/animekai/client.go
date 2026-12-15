package animekai

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/wraient/curd/internal/curdhost"
)

const userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"

// maxBodyBytes caps every response read: catalog pages are a few hundred KB
// and the sources endpoint a few KB, so anything larger is not real data.
const maxBodyBytes = 4 << 20

var baseURL = "https://animekai.be"

func newRequest(rawURL string) (*http.Request, error) {
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Referer", baseURL+"/")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	return req, nil
}

func fetchBytes(rawURL string) ([]byte, error) {
	req, err := newRequest(rawURL)
	if err != nil {
		return nil, err
	}
	resp, err := curdhost.HTTPClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return nil, err
	}
	if !curdhost.HTTPStatusOK(resp.StatusCode) {
		return nil, curdhost.HTTPStatusError("animekai request", resp.StatusCode, body)
	}
	return body, nil
}

func fetchJSON(rawURL string, dest any) error {
	body, err := fetchBytes(rawURL)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, dest); err != nil {
		return fmt.Errorf("parse animekai response: %w", err)
	}
	return nil
}
