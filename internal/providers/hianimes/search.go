package hianimes

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/wraient/curd/internal/providers"
)

func searchAnime(query, mode string) ([]providers.SelectionOption, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, fmt.Errorf("empty search query")
	}
	_ = mode

	var results []animeResult
	if err := fetchJSON(http.MethodPost, apiBase+"/search", map[string]string{"title": query}, &results); err != nil {
		return nil, err
	}
	if len(results) == 0 {
		return nil, fmt.Errorf("no results for %q", query)
	}

	options := make([]providers.SelectionOption, 0, len(results))
	for _, item := range results {
		slug := pickSlug(item.Slugs)
		if slug == "" {
			continue
		}
		title := strings.TrimSpace(item.English)
		if title == "" {
			title = strings.TrimSpace(item.Title)
		}
		if title == "" {
			title = slug
		}
		episodes := int(item.TotalEpisodes)
		if episodes <= 0 {
			episodes = maxInt(int(item.TotalSubbed), int(item.TotalDubbed))
		}
		label := title
		if typ := strings.TrimSpace(item.Type); typ != "" {
			label += " · " + typ
		}
		if year := yearFromAired(item.Aired); year > 0 {
			label += fmt.Sprintf(" · %d", year)
		}
		if episodes > 0 {
			label += fmt.Sprintf(" · %d eps", episodes)
		}
		options = append(options, providers.SelectionOption{
			Key:       slug,
			Label:     label,
			Title:     title,
			Thumbnail: strings.TrimSpace(item.Image),
			ExtraData: SearchItem{
				Slug:          slug,
				Title:         title,
				JapaneseTitle: strings.TrimSpace(item.Japanese),
				Type:          strings.TrimSpace(item.Type),
				Episodes:      episodes,
				MalID:         item.MalID,
			},
		})
	}
	if len(options) == 0 {
		return nil, fmt.Errorf("no results for %q", query)
	}
	return options, nil
}

// pickSlug mirrors the site's preference for slugs[10], but skips
// placeholders ("null", "a0", "a1", ...) so a result is only offered when it
// has a slug that can actually be opened.
func pickSlug(slugs []string) string {
	if len(slugs) > 10 {
		if slug := strings.TrimSpace(slugs[10]); !isPlaceholderSlug(slug) {
			return slug
		}
	}
	for _, slug := range slugs {
		if slug := strings.TrimSpace(slug); !isPlaceholderSlug(slug) {
			return slug
		}
	}
	return ""
}

func isPlaceholderSlug(slug string) bool {
	slug = strings.ToLower(strings.TrimSpace(slug))
	if slug == "" || slug == "null" {
		return true
	}
	if len(slug) > 1 && slug[0] == 'a' {
		if _, err := strconv.Atoi(slug[1:]); err == nil {
			return true
		}
	}
	return false
}

func yearFromAired(aired string) int {
	aired = strings.TrimSpace(aired)
	if len(aired) < 4 {
		return 0
	}
	year, _ := strconv.Atoi(aired[:4])
	return year
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
