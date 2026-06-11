package transfer

import "testing"

func TestDirectionString(t *testing.T) {
	if SpotifyToApple.String() != "Spotify → Apple Music" {
		t.Errorf("SpotifyToApple.String() = %q", SpotifyToApple.String())
	}
	if AppleToSpotify.String() != "Apple Music → Spotify" {
		t.Errorf("AppleToSpotify.String() = %q", AppleToSpotify.String())
	}
}
