// Package megaplay resolves MegaPlay-style embed pages (megaplay.buzz and
// its mirrors such as zokoanime.video) into playable HLS URLs plus subtitle
// hints. Several providers embed the same player, so the page scraping, the
// AES-CBC "enc" payload and the caption picking live here once.
package megaplay

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/wraient/curd/internal/curdhost"
)

const userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"

// maxBodyBytes bounds every player response read; embeds and getSources
// payloads are a few KB, so the cap only guards against pathological bodies.
const maxBodyBytes = 4 << 20

var dataIDRE = regexp.MustCompile(`data-id="(\d+)"`)

// Track is one subtitle track from the getSources payload.
type Track struct {
	File    string `json:"file"`
	Label   string `json:"label"`
	Kind    string `json:"kind"`
	Default bool   `json:"default"`
}

// Sources mirrors the getSources response. Newer player builds moved the
// stream URL from sources.file into the encrypted "enc" field.
type Sources struct {
	Sources struct {
		File string `json:"file"`
	} `json:"sources"`
	Enc    string  `json:"enc"`
	Tracks []Track `json:"tracks"`
}

// Resolve turns an embed URL into a stream URL and an optional subtitle URL.
// mode is "sub" or "dub"; dub payloads carry no useful caption tracks.
func Resolve(embedURL, mode string) (streamURL, subtitleURL string, err error) {
	embedURL = strings.TrimSpace(embedURL)
	parsed, err := url.Parse(embedURL)
	if err != nil || parsed.Host == "" {
		return "", "", fmt.Errorf("invalid embed url %q", embedURL)
	}
	mode = strings.ToLower(strings.TrimSpace(mode))
	if embedMode := EmbedMode(embedURL); embedMode != "" && mode != "" && embedMode != mode {
		return "", "", fmt.Errorf("embed is %s but %s was requested", embedMode, mode)
	}

	page, err := fetch(embedURL, embedURL)
	if err != nil {
		return "", "", err
	}
	match := dataIDRE.FindStringSubmatch(string(page))
	if len(match) < 2 {
		return "", "", fmt.Errorf("megaplay data-id not found")
	}

	sourcesURL := fmt.Sprintf("%s://%s/stream/getSources?id=%s", parsed.Scheme, parsed.Host, match[1])
	raw, err := fetch(sourcesURL, embedURL)
	if err != nil {
		return "", "", err
	}
	var payload Sources
	if err := json.Unmarshal(raw, &payload); err != nil {
		return "", "", fmt.Errorf("parse megaplay sources: %w", err)
	}

	streamURL = strings.TrimSpace(payload.Sources.File)
	if streamURL == "" && strings.TrimSpace(payload.Enc) != "" {
		streamURL, err = DecryptEnc(payload.Enc)
		if err != nil {
			return "", "", fmt.Errorf("decrypt megaplay stream: %w", err)
		}
	}
	if streamURL == "" {
		return "", "", fmt.Errorf("megaplay stream url missing")
	}
	// Fail closed: never hand a non-http(s) token to the player.
	resolved, err := url.Parse(streamURL)
	if err != nil || (resolved.Scheme != "http" && resolved.Scheme != "https") || resolved.Host == "" {
		return "", "", fmt.Errorf("megaplay returned a non-playable stream url %q", streamURL)
	}
	return streamURL, PickSubtitle(payload.Tracks, mode), nil
}

// Origin returns the scheme://host/ origin of an embed URL. Stream CDNs
// validate the player origin as Referer, not the catalog site that linked it.
func Origin(embedURL string) string {
	parsed, err := url.Parse(strings.TrimSpace(embedURL))
	if err != nil || parsed.Host == "" {
		return ""
	}
	return parsed.Scheme + "://" + parsed.Host + "/"
}

// Preferred orders embeds so MegaPlay-hosted ones come first: they are the
// origin the stream CDNs accept as Referer.
func Preferred(embeds []string) []string {
	ordered := make([]string, 0, len(embeds))
	for _, embed := range embeds {
		if strings.Contains(strings.ToLower(embed), "megaplay") {
			ordered = append(ordered, embed)
		}
	}
	for _, embed := range embeds {
		if !strings.Contains(strings.ToLower(embed), "megaplay") {
			ordered = append(ordered, embed)
		}
	}
	return ordered
}

// EmbedMode returns the sub/dub mode encoded in an embed URL path, if any.
func EmbedMode(embedURL string) string {
	parsed, err := url.Parse(strings.TrimSpace(embedURL))
	if err != nil {
		return ""
	}
	for _, segment := range strings.Split(strings.ToLower(parsed.Path), "/") {
		if segment == "sub" || segment == "dub" {
			return segment
		}
	}
	return ""
}

// PickSubtitle selects the best caption track: the default or English one for
// sub playback, none for dub.
func PickSubtitle(tracks []Track, mode string) string {
	if strings.EqualFold(strings.TrimSpace(mode), "dub") {
		return ""
	}
	var fallback string
	for _, track := range tracks {
		file := strings.TrimSpace(track.File)
		if file == "" || !strings.EqualFold(strings.TrimSpace(track.Kind), "captions") {
			continue
		}
		label := strings.ToLower(strings.TrimSpace(track.Label))
		if track.Default || strings.Contains(label, "english") {
			return file
		}
		if fallback == "" {
			fallback = file
		}
	}
	return fallback
}

// megaplayEncKey and megaplayEncIV mirror the AES-CBC parameters in the
// player bundle. If they rotate it, these values need re-extracting.
var (
	megaplayEncKey = []byte("i?LMTAx0Q6,:}50U")
	megaplayEncIV  = []byte("W0;27ToaUpl_P%'c")
)

// DecryptEnc decrypts the "enc" field of a getSources response.
func DecryptEnc(enc string) (string, error) {
	s := strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(enc), "-", "+"), "_", "/")
	if m := len(s) % 4; m != 0 {
		s += strings.Repeat("=", 4-m)
	}
	ciphertext, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return "", fmt.Errorf("decode megaplay payload: %w", err)
	}
	if len(ciphertext) == 0 || len(ciphertext)%aes.BlockSize != 0 {
		return "", fmt.Errorf("invalid megaplay payload length %d", len(ciphertext))
	}
	key := make([]byte, 32)
	copy(key, megaplayEncKey)
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	plain := make([]byte, len(ciphertext))
	cipher.NewCBCDecrypter(block, megaplayEncIV).CryptBlocks(plain, ciphertext)
	pad := int(plain[len(plain)-1])
	if pad <= 0 || pad > aes.BlockSize || pad > len(plain) {
		return "", fmt.Errorf("invalid megaplay padding")
	}
	plain = plain[:len(plain)-pad]

	var payload struct {
		File string `json:"file"`
	}
	if err := json.Unmarshal(plain, &payload); err != nil {
		return "", fmt.Errorf("parse decrypted megaplay payload: %w", err)
	}
	if strings.TrimSpace(payload.File) == "" {
		return "", fmt.Errorf("decrypted megaplay payload has no file")
	}
	return strings.TrimSpace(payload.File), nil
}

func fetch(rawURL, referer string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	// getSources rejects non-AJAX callers with 403, so every player call
	// carries the same marker a browser XHR would.
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("Accept", "application/json, text/html, */*")
	if referer != "" {
		req.Header.Set("Referer", referer)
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
		return nil, curdhost.HTTPStatusError("megaplay request", resp.StatusCode, body)
	}
	return body, nil
}
