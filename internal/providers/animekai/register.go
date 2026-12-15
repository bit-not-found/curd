package animekai

import "github.com/wraient/curd/internal/providers"

func init() {
	providers.Register(providers.Meta{
		Name:    "animekai",
		Aliases: []string{"anime-kai", "kai"},
		// Streams come from MegaPlay embeds, and that CDN validates the
		// player origin as Referer. Prefetched links lose their per-stream
		// hint, so the registry fallback must already be the player origin.
		Referrer: "https://megaplay.buzz/",
	}, func() providers.Provider {
		return &Provider{}
	})
}
