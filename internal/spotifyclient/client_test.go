package spotifyclient

import "testing"

func TestStripURIPrefix(t *testing.T) {
	cases := map[string]string{
		"spotify:track:abc123":   "abc123",
		"abc123":                 "abc123",         // already an ID
		"spotify:track:":         "spotify:track:", // too short to be a real URI; left as-is
		"spotify:album:xyz":      "spotify:album:xyz",
		"spotify:track:1a2b3c4d": "1a2b3c4d",
	}
	for in, want := range cases {
		if got := stripURIPrefix(in); got != want {
			t.Errorf("stripURIPrefix(%q) = %q, want %q", in, got, want)
		}
	}
}
