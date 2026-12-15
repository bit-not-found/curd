package hianimes

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/wraient/curd/internal/providers"
)

func episodesList(slug, mode string) ([]string, error) {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return nil, fmt.Errorf("empty show id")
	}
	details, err := fetchAnimeDetails(slug)
	if err != nil {
		return nil, err
	}
	episodes, err := fetchEpisodes(details.Anime.ID, totalEpisodes(details))
	if err != nil {
		return nil, err
	}
	mode = providers.NormalizeTranslationType(mode)
	numbers := make([]string, 0, len(episodes))
	for _, episode := range episodes {
		if !episodeHasMode(episode, mode) {
			continue
		}
		numbers = append(numbers, strconv.Itoa(episode.EpisodeNumber))
	}
	if len(numbers) == 0 {
		return nil, fmt.Errorf("hianimes has no %s episodes for %q", mode, slug)
	}
	return numbers, nil
}

func fetchAnimeDetails(slug string) (animeDetails, error) {
	var details animeDetails
	err := fetchJSON(http.MethodGet, fmt.Sprintf("%s/anime/%s", apiBase, url.PathEscape(slug)), nil, &details)
	if err != nil {
		return animeDetails{}, err
	}
	if strings.TrimSpace(details.Anime.ID) == "" {
		return animeDetails{}, fmt.Errorf("hianimes anime %q has no id", slug)
	}
	return details, nil
}

func totalEpisodes(details animeDetails) int {
	total := int(details.Anime.TotalEpisodes)
	if total <= 0 {
		total = maxInt(int(details.Anime.TotalSubbed), int(details.Anime.TotalDubbed))
	}
	if total <= 0 {
		// Unknown count: the API accepts a wide range and returns what exists.
		total = 5000
	}
	return total
}

func fetchEpisodes(animeID string, total int) ([]episodeItem, error) {
	if total <= 0 {
		total = 5000
	}
	var payload episodesResponse
	endpoint := fmt.Sprintf("%s/episodes/%s?start=1&end=%d", apiBase, url.PathEscape(animeID), total)
	if err := fetchJSON(http.MethodGet, endpoint, nil, &payload); err != nil {
		return nil, err
	}
	return payload.Episodes, nil
}

func episodeHasMode(episode episodeItem, mode string) bool {
	if mode == "dub" {
		return len(episode.Link.Dub) > 0
	}
	return len(episode.Link.Sub) > 0
}
