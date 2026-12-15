package anipub

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/wraient/curd/internal/providers"
	"github.com/wraient/curd/internal/providers/megaplay"
)

var (
	videoPathRE = regexp.MustCompile(`/video/(\d+)/(sub|dub)`)
	playPathRE  = regexp.MustCompile(`/play/\d+/\d+/(sub|dub)`)
	iframeSrcRE = regexp.MustCompile(`(?i)(?:src|data-src)=["']?(https?://[^"'\s>]+)`)
	playerHosts = []string{"megaplay", "zokoanime"}
)

// resolveMegaplayStream normalizes an anipub player link (megaplay id,
// /play/ page, or a third-party embed such as gogoanime) to a MegaPlay embed,
// then resolves it. The requested mode must match the embed's own mode: the
// catalog sometimes only lists dub links, and silently playing dub audio for a
// sub request is worse than a clear error.
func resolveMegaplayStream(videoLink, mode string) (string, string, error) {
	streamURL, subtitle, _, err := resolveMegaplayStreamWithOrigin(videoLink, mode)
	return streamURL, subtitle, err
}

// resolveMegaplayStreamWithOrigin also returns the player origin that must be
// used as Referer for both validation and the mpv hint.
func resolveMegaplayStreamWithOrigin(videoLink, mode string) (streamURL, subtitle, referer string, err error) {
	embedURL, linkMode, err := normalizeVideoLink(videoLink)
	if err != nil {
		return "", "", "", err
	}
	mode = providers.NormalizeTranslationType(mode)
	if linkMode != "" && linkMode != mode {
		return "", "", "", fmt.Errorf("anipub has no %s stream for this episode (only %s)", mode, linkMode)
	}
	streamURL, subtitle, err = megaplay.Resolve(embedURL, mode)
	if err != nil {
		return "", "", "", err
	}
	return streamURL, subtitle, megaplay.Origin(embedURL), nil
}

func normalizeVideoLink(videoLink string) (string, string, error) {
	videoLink = strings.TrimSpace(videoLink)
	videoLink = strings.TrimPrefix(videoLink, "src=")
	videoLink = strings.TrimSpace(videoLink)
	if videoLink == "" {
		return "", "", fmt.Errorf("empty video link")
	}
	parsed, err := url.Parse(videoLink)
	if err != nil {
		return "", "", fmt.Errorf("parse video link: %w", err)
	}

	if matches := videoPathRE.FindStringSubmatch(parsed.Path); len(matches) >= 3 {
		return fmt.Sprintf("%s/stream/s-2/%s/%s", megaplayBaseURL, matches[1], matches[2]), matches[2], nil
	}
	if matches := playPathRE.FindStringSubmatch(parsed.Path); len(matches) >= 2 {
		return followEmbedPage(videoLink)
	}
	if isPlayerHost(parsed.Host) {
		return videoLink, megaplay.EmbedMode(videoLink), nil
	}
	return followEmbedPage(videoLink)
}

// followEmbedPage fetches a wrapper page (anipub /play, gogoanime streaming,
// ...) and returns the MegaPlay embed iframe it loads.
func followEmbedPage(pageURL string) (string, string, error) {
	referer := megaplay.Origin(pageURL)
	if referer == "" {
		referer = baseURL + "/"
	}
	html, err := fetchString(pageURL, referer)
	if err != nil {
		return "", "", err
	}
	var fallback string
	for _, match := range iframeSrcRE.FindAllStringSubmatch(html, -1) {
		candidate := strings.TrimSpace(match[1])
		parsed, err := url.Parse(candidate)
		if err != nil {
			continue
		}
		if isPlayerHost(parsed.Host) {
			return candidate, megaplay.EmbedMode(candidate), nil
		}
		if fallback == "" && strings.Contains(parsed.Path, "/stream/") {
			fallback = candidate
		}
	}
	if fallback != "" {
		return fallback, megaplay.EmbedMode(fallback), nil
	}
	return "", "", fmt.Errorf("unsupported video link %q", pageURL)
}

func isPlayerHost(host string) bool {
	host = strings.ToLower(host)
	for _, hint := range playerHosts {
		if strings.Contains(host, hint) {
			return true
		}
	}
	return false
}

// decryptMegaplayEnc is kept as a package-local shim for the existing tests;
// the implementation lives in the shared megaplay package.
func decryptMegaplayEnc(enc string) (string, error) {
	return megaplay.DecryptEnc(enc)
}
