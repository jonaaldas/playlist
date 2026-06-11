package cmd

import (
	"testing"

	"github.com/jonaaldas/playlist/internal/transfer"
)

func TestResolveDirection(t *testing.T) {
	got, err := resolveDirection("spotify-to-apple")
	if err != nil || got != transfer.SpotifyToApple {
		t.Errorf("spotify-to-apple = (%v, %v)", got, err)
	}
	got, err = resolveDirection("apple-to-spotify")
	if err != nil || got != transfer.AppleToSpotify {
		t.Errorf("apple-to-spotify = (%v, %v)", got, err)
	}
	if _, err := resolveDirection("sideways"); err == nil {
		t.Error("expected error for unknown direction")
	}
}
