package hianimes

import (
	"fmt"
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

	details, err := fetchAnimeDetails(slug)
	if err != nil {
		return nil, nil, err
	}
	episodes, err := fetchEpisodes(details.Anime.ID, totalEpisodes(details))
	if err != nil {
		return nil, nil, err
	}

	var target *episodeItem
	for i := range episodes {
		if episodes[i].EpisodeNumber == epNo {
			target = &episodes[i]
			break
		}
	}
	if target == nil {
		return nil, nil, fmt.Errorf("hianimes has no episode %d for %q", epNo, slug)
	}

	embeds := target.Link.Sub
	if mode == "dub" {
		embeds = target.Link.Dub
	}
	if len(embeds) == 0 {
		return nil, nil, fmt.Errorf("hianimes has no %s stream for episode %d", mode, epNo)
	}

	embeds = megaplay.Preferred(embeds)
	links := make([]string, 0, len(embeds))
	hints := make(map[string]providers.StreamPlaybackHint, len(embeds))
	seen := make(map[string]struct{}, len(embeds))
	var lastErr error
	for _, embed := range embeds {
		embed = strings.TrimSpace(embed)
		if !strings.HasPrefix(embed, "http://") && !strings.HasPrefix(embed, "https://") {
			lastErr = fmt.Errorf("invalid hianimes embed %q", embed)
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
			curdhost.Log(fmt.Sprintf("hianimes stream %q rejected: %v", streamURL, err))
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
		return nil, nil, fmt.Errorf("resolve hianimes %s stream for episode %d: %w", mode, epNo, lastErr)
	}
	return nil, nil, fmt.Errorf("no %s streams found for episode %d", mode, epNo)
}
