package anipub

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/wraient/curd/internal/curdhost"
)

const userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"

// maxBodyBytes caps every response body read. Real anipub payloads (search
// JSON, info JSON, details JSON, megaplay pages) are tens of KB; the cap only
// bounds tail latency/memory on pathological responses.
const maxBodyBytes = 4 << 20

var (
	baseURL         = "https://anipub.org"
	megaplayBaseURL = "https://megaplay.buzz"
)

func newRequest(method, rawURL, referer string) (*http.Request, error) {
	req, err := http.NewRequest(method, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	return req, nil
}

type anipubRequestOptions struct {
	accept  string
	referer string
}

func fetchJSON(rawURL, referer string, dest any) error {
	body, err := fetchRaw(rawURL, anipubRequestOptions{accept: "application/json", referer: referer})
	if err != nil {
		return err
	}
	if dest == nil {
		return nil
	}
	if err := json.Unmarshal(body, dest); err != nil {
		return fmt.Errorf("parse anipub response: %w", err)
	}
	return nil
}

func fetchString(rawURL, referer string) (string, error) {
	body, err := fetchRaw(rawURL, anipubRequestOptions{referer: referer})
	if err != nil {
		return "", err
	}
	return string(body), nil
}

func fetchRaw(rawURL string, options anipubRequestOptions) ([]byte, error) {
	const maxRetries = 3
	// The host abandons a provider search after 15s, so retries must fit in
	// a small budget instead of sleeping on an upstream hint for minutes.
	deadline := time.Now().Add(8 * time.Second)
	for attempt := 0; attempt <= maxRetries; attempt++ {
		body, status, err := doAnipubRequest(rawURL, options)
		if err != nil {
			return nil, err
		}
		if status == http.StatusTooManyRequests && attempt < maxRetries {
			wait := rateLimitBackoff(attempt, body)
			if remaining := time.Until(deadline); remaining <= 0 || wait > remaining {
				return nil, curdhost.HTTPStatusError("anipub request", status, body)
			}
			time.Sleep(wait)
			continue
		}
		if !curdhost.HTTPStatusOK(status) {
			return nil, curdhost.HTTPStatusError("anipub request", status, body)
		}
		return body, nil
	}
	return nil, fmt.Errorf("anipub request failed after %d attempts", maxRetries+1)
}

func doAnipubRequest(rawURL string, options anipubRequestOptions) (body []byte, status int, err error) {
	req, err := newRequest(http.MethodGet, rawURL, options.referer)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Accept", "application/json, text/html, */*")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	if options.accept != "" {
		req.Header.Set("Accept", options.accept)
	}

	resp, err := curdhost.HTTPClient().Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return nil, 0, err
	}
	return raw, resp.StatusCode, nil
}

// rateLimitBackoff computes how long to wait before retrying in response to
// anipub's aggressive per-IP rate limits. It honors a hint embedded in the
// error message (e.g. "try again in a minute", "Wait 60s") and otherwise
// applies an exponential backoff.
func rateLimitBackoff(attempt int, body []byte) time.Duration {
	if hint := retryHintSeconds(body); hint > 0 && hint <= 120 {
		return time.Duration(hint) * time.Second
	}
	return time.Duration(1<<uint(attempt)) * time.Second
}

var (
	retryMinuteRE  = regexp.MustCompile(`(?i)(?:in|wait|after)\s+(?:\D{0,10})?(\d+)\s*minutes?|(?:\D{0,20})?(\d+)\s*m\b`)
	retrySecondRE  = regexp.MustCompile(`(?i)(?:in|wait|after)\s+(?:a\s+)?(\d+)\s*seconds?|(?:\D{0,20})?(\d+)\s*s\b`)
	retryAMinuteRE = regexp.MustCompile(`(?i)a minute`)
)

func retryHintSeconds(body []byte) int {
	message := string(body)
	if retryAMinuteRE.MatchString(message) {
		return 60
	}
	if matches := retryMinuteRE.FindStringSubmatch(message); len(matches) > 1 {
		if seconds, err := strconv.Atoi(parseFirst(matches[1:])); err == nil && seconds > 0 {
			return seconds * 60
		}
	}
	if matches := retrySecondRE.FindStringSubmatch(message); len(matches) > 1 {
		if seconds, err := strconv.Atoi(parseFirst(matches[1:])); err == nil && seconds > 0 {
			return seconds
		}
	}
	return 0
}

func parseFirst(groups []string) string {
	for _, group := range groups {
		if group != "" {
			return group
		}
	}
	return ""
}

func searchURL(query string) string {
	return fmt.Sprintf("%s/api/search/%s", baseURL, url.PathEscape(strings.TrimSpace(query)))
}

func infoURL(showID string) string {
	return fmt.Sprintf("%s/api/info/%s", baseURL, url.PathEscape(strings.TrimSpace(showID)))
}

func detailsURL(showID string) string {
	return fmt.Sprintf("%s/v1/api/details/%s", baseURL, url.PathEscape(strings.TrimSpace(showID)))
}

func thumbnailFromInfo(info infoResponse, fallback string) string {
	for _, candidate := range []string{info.Image, info.Cover, fallback} {
		candidate = strings.TrimSpace(candidate)
		if candidate != "" {
			return candidate
		}
	}
	return ""
}
