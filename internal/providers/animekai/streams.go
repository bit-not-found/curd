package animekai

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/wraient/curd/internal/curdhost"
	"github.com/wraient/curd/internal/providers"
	"github.com/wraient/curd/internal/providers/hlsverify"
	"github.com/wraient/curd/internal/providers/megaplay"
	"github.com/wraient/curd/internal/providers/substyle"
)

func getEpisodeStreamsForMode(slug string, config providers.PlaybackConfig, epNo int) ([]string, map[string]providers.StreamPlaybackHint, error) {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return nil, nil, fmt.Errorf("empty show id")
	}
	if epNo <= 0 {
		return nil, nil, fmt.Errorf("invalid episode number %d", epNo)
	}
	mode := providers.NormalizeTranslationType(config.SubOrDub)
	if mode == "sub" {
		// This provider only has soft subs; Choose degrades a hard
		// preference explicitly instead of silently ignoring it.
		if _, err := substyle.Choose(true, false, config.SubStyle); err != nil {
			return nil, nil, err
		}
	}

	var payload sourcesResponse
	sourcesURL := fmt.Sprintf("%s/watch/%s/ep/%d/sources", baseURL, url.PathEscape(slug), epNo)
	if err := fetchJSON(sourcesURL, &payload); err != nil {
		return nil, nil, err
	}
	entries := payload.Sources[mode]
	if len(entries) == 0 {
		return nil, nil, fmt.Errorf("animekai has no %s servers for episode %d", mode, epNo)
	}

	links := make([]string, 0, len(entries))
	hints := make(map[string]providers.StreamPlaybackHint, len(entries))
	seen := make(map[string]struct{}, len(entries))
	var lastErr error
	for _, entry := range entries {
		embed := strings.TrimSpace(entry.SourceURL)
		if !strings.HasPrefix(embed, "http://") && !strings.HasPrefix(embed, "https://") {
			lastErr = fmt.Errorf("invalid animekai server url %q", embed)
			continue
		}
		streamURL, subtitle, err := megaplay.Resolve(embed, mode)
		if err != nil {
			lastErr = err
			continue
		}
		if _, exists := seen[streamURL]; exists {
			continue
		}
		referer := megaplay.Origin(embed)
		if err := hlsverify.Validate(streamURL, hlsverify.Options{Referer: referer, UserAgent: userAgent}); err != nil {
			curdhost.Log(fmt.Sprintf("animekai stream %q rejected: %v", streamURL, err))
			lastErr = err
			continue
		}
		seen[streamURL] = struct{}{}
		links = append(links, streamURL)
		hints[streamURL] = providers.StreamPlaybackHint{Referrer: referer, Subtitle: subtitle}
	}

	if len(links) > 0 {
		return links, hints, nil
	}
	if lastErr != nil {
		return nil, nil, fmt.Errorf("resolve animekai %s stream for episode %d: %w", mode, epNo, lastErr)
	}
	return nil, nil, fmt.Errorf("no %s streams found for episode %d", mode, epNo)
}
