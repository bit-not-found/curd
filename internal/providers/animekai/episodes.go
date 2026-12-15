package animekai

import (
	"fmt"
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
	mode = providers.NormalizeTranslationType(mode)
	body, err := fetchBytes(baseURL + "/watch/" + url.PathEscape(slug))
	if err != nil {
		return nil, err
	}
	numbers := parseEpisodes(string(body), mode)
	if len(numbers) == 0 {
		return nil, fmt.Errorf("animekai has no %s episodes for %q", mode, slug)
	}
	episodes := make([]string, 0, len(numbers))
	for _, number := range numbers {
		episodes = append(episodes, strconv.Itoa(number))
	}
	return episodes, nil
}
