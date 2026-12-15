package hianimes

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
)

// SearchItem is stored in SelectionOption.ExtraData for mapping hints.
type SearchItem struct {
	Slug          string
	Title         string
	JapaneseTitle string
	Type          string
	Episodes      int
	MalID         int
}

// flexInt accepts the API's mixed number/string/null counts.
type flexInt int

func (f *flexInt) UnmarshalJSON(raw []byte) error {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		*f = 0
		return nil
	}
	text := strings.Trim(string(raw), `"`)
	if text == "" {
		*f = 0
		return nil
	}
	value, err := strconv.Atoi(text)
	if err != nil {
		return fmt.Errorf("invalid count %q: %w", text, err)
	}
	*f = flexInt(value)
	return nil
}

type animeResult struct {
	Title         string   `json:"title"`
	English       string   `json:"English"`
	Japanese      string   `json:"Japanese"`
	Slugs         []string `json:"slugs"`
	MalID         int      `json:"mal_id"`
	TotalEpisodes flexInt  `json:"totalEpisodes"`
	TotalSubbed   flexInt  `json:"totalSubbed"`
	TotalDubbed   flexInt  `json:"totalDubbed"`
	Image         string   `json:"image"`
	Type          string   `json:"Type"`
	Aired         string   `json:"Aired"`
}

type animeDetails struct {
	Anime struct {
		ID            string  `json:"_id"`
		Title         string  `json:"title"`
		MalID         int     `json:"mal_id"`
		TotalEpisodes flexInt `json:"totalEpisodes"`
		TotalSubbed   flexInt `json:"totalSubbed"`
		TotalDubbed   flexInt `json:"totalDubbed"`
	} `json:"anime"`
}

type episodeLink struct {
	Sub []string `json:"sub"`
	Dub []string `json:"dub"`
}

type episodeItem struct {
	ID            string      `json:"_id"`
	Slug          string      `json:"slug"`
	EpisodeNumber int         `json:"episodeNumber"`
	Title         string      `json:"title"`
	Link          episodeLink `json:"link"`
}

type episodesResponse struct {
	Total    int           `json:"total"`
	Episodes []episodeItem `json:"episodes"`
}
