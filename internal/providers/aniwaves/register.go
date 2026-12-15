package aniwaves

import "github.com/wraient/curd/internal/providers"

func init() {
	providers.Register(providers.Meta{
		Name:     "aniwaves",
		Aliases:  []string{"aniwave", "ani-waves"},
		Referrer: "https://aniwaves.tv/",
		// aniwaves.tv now serves a parked-domain lander; the old ajax
		// catalog endpoints return 404. Re-enable if the site comes back.
		DefaultDisabled: true,
		DisableReason:   "aniwaves.tv is parked (upstream gone); no catalog or stream endpoints remain",
		// vhscdn stream URLs are short-lived session URLs: prefetched
		// next-episode links die before the current episode ends.
		NoPrefetch: true,
	}, func() providers.Provider {
		return &Provider{}
	})
}
