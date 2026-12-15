package animekai

// SearchItem is stored in SelectionOption.ExtraData for mapping hints.
type SearchItem struct {
	Slug          string
	Title         string
	JapaneseTitle string
	Type          string
	Episodes      int
}

type sourceEntry struct {
	ID         int    `json:"id"`
	ServerName string `json:"server_name"`
	SourceURL  string `json:"source_url"`
}

type sourcesResponse struct {
	Episode struct {
		ID     int    `json:"id"`
		Number int    `json:"number"`
		Title  string `json:"title_english"`
	} `json:"episode"`
	Sources map[string][]sourceEntry `json:"sources"`
}
