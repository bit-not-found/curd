package animekai

import (
	"fmt"
	"html"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/wraient/curd/internal/providers"
)

var (
	itemSplitRE   = regexp.MustCompile(`<div class="aitem[^"]*">`)
	watchHrefRE   = regexp.MustCompile(`href="(?:https?://[^"/]+)?/watch/([^"#?/]+)"`)
	titleAttrRE   = regexp.MustCompile(`(?s)<a class="title[^"]*"[^>]*title="([^"]*)"`)
	titleTextRE   = regexp.MustCompile(`(?s)<a class="title[^"]*"[^>]*>(.*?)</a>`)
	japaneseRE    = regexp.MustCompile(`data-jp="([^"]*)"`)
	posterRE      = regexp.MustCompile(`<img src="([^"]+)"`)
	subCountRE    = regexp.MustCompile(`(?s)<span class="sub">.*?(\d+)</span>`)
	itemTypeRE    = regexp.MustCompile(`<span><b>([^<]+)</b></span>`)
	episodeLinkRE = regexp.MustCompile(`<a href="[^"]*/ep-(\d+)"([^>]*)>`)
	episodeNumRE  = regexp.MustCompile(`num="(\d+)"`)
)

func searchAnime(query, mode string) ([]providers.SelectionOption, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, fmt.Errorf("empty search query")
	}
	_ = mode

	body, err := fetchBytes(baseURL + "/browse?keyword=" + url.QueryEscape(query))
	if err != nil {
		return nil, err
	}
	options := parseSearchHTML(string(body))
	if len(options) == 0 {
		return nil, fmt.Errorf("no results for %q", query)
	}
	return options, nil
}

func parseSearchHTML(page string) []providers.SelectionOption {
	parts := itemSplitRE.Split(page, -1)
	options := make([]providers.SelectionOption, 0, len(parts)-1)
	seen := make(map[string]struct{})
	for _, part := range parts[1:] {
		slug := firstGroup(watchHrefRE, part)
		slug = strings.TrimSpace(slug)
		if slug == "" {
			continue
		}
		if _, exists := seen[slug]; exists {
			continue
		}
		seen[slug] = struct{}{}

		title := strings.TrimSpace(html.UnescapeString(firstGroup(titleAttrRE, part)))
		if title == "" {
			title = strings.TrimSpace(html.UnescapeString(stripTags(firstGroup(titleTextRE, part))))
		}
		if title == "" {
			title = slug
		}
		japanese := strings.TrimSpace(html.UnescapeString(firstGroup(japaneseRE, part)))
		typ := strings.TrimSpace(firstGroup(itemTypeRE, part))
		episodes, _ := strconv.Atoi(firstGroup(subCountRE, part))

		label := title
		if typ != "" {
			label += " · " + typ
		}
		if episodes > 0 {
			label += fmt.Sprintf(" · %d eps", episodes)
		}
		options = append(options, providers.SelectionOption{
			Key:       slug,
			Label:     label,
			Title:     title,
			Thumbnail: strings.TrimSpace(firstGroup(posterRE, part)),
			ExtraData: SearchItem{
				Slug:          slug,
				Title:         title,
				JapaneseTitle: japanese,
				Type:          typ,
				Episodes:      episodes,
			},
		})
	}
	return options
}

func firstGroup(re *regexp.Regexp, s string) string {
	match := re.FindStringSubmatch(s)
	if len(match) < 2 {
		return ""
	}
	return match[1]
}

var tagsRE = regexp.MustCompile(`<[^>]*>`)

func stripTags(s string) string {
	return tagsRE.ReplaceAllString(s, "")
}

// parseEpisodes returns episode numbers present on a show page. Flags are read
// per episode element; a page with no flags at all is treated as containing
// every episode so a markup change degrades to "list everything" instead of
// "list nothing".
func parseEpisodes(page, mode string) []int {
	matches := episodeLinkRE.FindAllStringSubmatch(page, -1)
	attrsByNumber := make(map[int]string, len(matches))
	anySub, anyDub := false, false
	for _, match := range matches {
		attrs := match[2]
		number, err := strconv.Atoi(match[1])
		if err != nil || number <= 0 {
			raw := firstGroup(episodeNumRE, attrs)
			number, err = strconv.Atoi(raw)
			if err != nil || number <= 0 {
				continue
			}
		}
		// An episode can appear in more than one range list; merge the
		// attributes instead of keeping only the first occurrence.
		attrsByNumber[number] = strings.TrimSpace(attrsByNumber[number] + " " + attrs)
		if strings.Contains(attrs, `data-sub="1"`) {
			anySub = true
		}
		if strings.Contains(attrs, `data-dub="1"`) {
			anyDub = true
		}
	}

	// Only filter when the page actually advertises flags for this mode;
	// otherwise a markup change degrades to listing every episode.
	requireFlag := ""
	if mode == "dub" && anyDub {
		requireFlag = `data-dub="1"`
	} else if mode != "dub" && anySub {
		requireFlag = `data-sub="1"`
	}

	numbers := make([]int, 0, len(attrsByNumber))
	for number, attrs := range attrsByNumber {
		if requireFlag != "" && !strings.Contains(attrs, requireFlag) {
			continue
		}
		numbers = append(numbers, number)
	}
	sort.Ints(numbers)
	return numbers
}
