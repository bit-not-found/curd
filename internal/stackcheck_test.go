package internal

import (
	"reflect"
	"testing"
)

func TestDefaultStackIsAnipmAnikotoAnilightAnimexHianimesAnimekaiAnipub(t *testing.T) {
	got := defaultEnabledProviderStack()
	want := []string{"anipm", "anikoto", "anilight", "animex", "hianimes", "animekai", "anipub"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("default stack = %v, want %v", got, want)
	}
	// Senshi and aniwaves are default-disabled while their upstreams are
	// down (see their register.go); re-add them here when re-enabled.
	for _, name := range []string{"aniwaves", "senshi", "anineko", "allanime", "animepahe"} {
		if ProviderEnabled(name) {
			t.Fatalf("%s should be disabled by default", name)
		}
		if ProviderDisabledReason(name) == "" {
			t.Fatalf("%s should have a disable reason", name)
		}
	}
}
