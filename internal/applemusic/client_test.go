package applemusic

import "testing"

func TestLibraryTrackToTrack_PrefersAttributeISRC(t *testing.T) {
	var lt libraryTrack
	lt.Attributes.Name = "Song"
	lt.Attributes.ArtistName = "Artist"
	lt.Attributes.AlbumName = "Album"
	lt.Attributes.ISRC = "USXXX0000001"
	lt.Attributes.DurationMS = 180000

	got := lt.toTrack()
	if got.ISRC != "USXXX0000001" {
		t.Errorf("ISRC = %q, want attribute ISRC", got.ISRC)
	}
	if got.Duration != 180 {
		t.Errorf("Duration = %d, want 180 (ms→s)", got.Duration)
	}
	if got.Title != "Song" || got.Artist != "Artist" || got.Album != "Album" {
		t.Errorf("unexpected mapping: %+v", got)
	}
}

func TestLibraryTrackToTrack_FallsBackToCatalogISRC(t *testing.T) {
	var lt libraryTrack
	lt.Attributes.Name = "Song"
	lt.Relationships.Catalog.Data = []struct {
		ID         string `json:"id"`
		Attributes struct {
			ISRC string `json:"isrc"`
		} `json:"attributes"`
	}{{ID: "123", Attributes: struct {
		ISRC string `json:"isrc"`
	}{ISRC: "GBXXX0000002"}}}

	if got := lt.toTrack(); got.ISRC != "GBXXX0000002" {
		t.Errorf("ISRC = %q, want catalog fallback GBXXX0000002", got.ISRC)
	}
}

func TestTruncate(t *testing.T) {
	if got := truncate("hello", 10); got != "hello" {
		t.Errorf("truncate short = %q, want unchanged", got)
	}
	if got := truncate("hello world", 5); got != "hello…" {
		t.Errorf("truncate long = %q, want \"hello…\"", got)
	}
}
