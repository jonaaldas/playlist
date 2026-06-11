package applemusic

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jonaaldas/playlist/internal/config"
)

const base = "https://api.music.apple.com"

// Client talks to the Apple Music API on behalf of a user.
type Client struct {
	cfg            *config.Config
	httpClient     *http.Client
	developerToken string
	storefront     string
}

// New builds an Apple Music client, refreshing the developer JWT if needed.
func New(cfg *config.Config) (*Client, error) {
	if cfg.AppleMusicUserToken == "" {
		return nil, errors.New("not logged in to Apple Music (run: playlist login apple)")
	}
	dev := cfg.AppleDeveloperToken
	if dev == "" || time.Until(cfg.AppleDeveloperTokenExpiresAt) < time.Hour {
		t, exp, err := MintDeveloperToken(cfg)
		if err != nil {
			return nil, err
		}
		dev = t
		cfg.AppleDeveloperToken = t
		cfg.AppleDeveloperTokenExpiresAt = exp
		_ = cfg.Save()
	}
	return &Client{
		cfg:            cfg,
		httpClient:     &http.Client{Timeout: 30 * time.Second},
		developerToken: dev,
	}, nil
}

func (c *Client) do(ctx context.Context, method, path string, body []byte) ([]byte, error) {
	for attempt := 0; ; attempt++ {
		var bodyR io.Reader
		if body != nil {
			bodyR = bytes.NewReader(body)
		}
		req, err := http.NewRequestWithContext(ctx, method, base+path, bodyR)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+c.developerToken)
		req.Header.Set("Music-User-Token", c.cfg.AppleMusicUserToken)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := c.httpClient.Do(req)
		if err != nil {
			return nil, err
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()

		// Back off on rate limiting / transient unavailability and retry.
		if (resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable) && attempt < maxRateLimitRetries {
			if err := waitRetryAfter(ctx, resp.Header.Get("Retry-After")); err != nil {
				return nil, err
			}
			continue
		}
		if resp.StatusCode >= 400 {
			return nil, fmt.Errorf("apple music %s %s: %d %s", method, path, resp.StatusCode, truncate(string(b), 500))
		}
		return b, nil
	}
}

const maxRateLimitRetries = 5

// waitRetryAfter sleeps for the duration indicated by a Retry-After header
// (in seconds), defaulting to 2s when absent or unparseable. It returns early
// with the context error if the context is cancelled while waiting.
func waitRetryAfter(ctx context.Context, header string) error {
	wait := 2 * time.Second
	if secs, err := strconv.Atoi(strings.TrimSpace(header)); err == nil && secs > 0 {
		wait = time.Duration(secs) * time.Second
	}
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// Storefront returns the user's storefront (e.g. "us"), caching the value.
func (c *Client) Storefront(ctx context.Context) (string, error) {
	if c.storefront != "" {
		return c.storefront, nil
	}
	b, err := c.do(ctx, http.MethodGet, "/v1/me/storefront", nil)
	if err != nil {
		return "", err
	}
	var resp struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &resp); err != nil {
		return "", err
	}
	if len(resp.Data) == 0 {
		return "", errors.New("no storefront returned")
	}
	c.storefront = resp.Data[0].ID
	return c.storefront, nil
}

// Playlist is a provider-agnostic Apple Music playlist summary.
type Playlist struct {
	ID      string
	Name    string
	IsLiked bool
}

// UserPlaylists lists the user's library playlists.
func (c *Client) UserPlaylists(ctx context.Context) ([]Playlist, error) {
	out := []Playlist{{ID: "__liked__", Name: "Favorited (Library)", IsLiked: true}}
	next := "/v1/me/library/playlists?limit=100"
	for next != "" {
		b, err := c.do(ctx, http.MethodGet, next, nil)
		if err != nil {
			return nil, err
		}
		var resp struct {
			Data []struct {
				ID         string `json:"id"`
				Attributes struct {
					Name string `json:"name"`
				} `json:"attributes"`
			} `json:"data"`
			Next string `json:"next"`
		}
		if err := json.Unmarshal(b, &resp); err != nil {
			return nil, err
		}
		for _, p := range resp.Data {
			out = append(out, Playlist{ID: p.ID, Name: p.Attributes.Name})
		}
		next = resp.Next
	}
	return out, nil
}

// PlaylistTracks lists tracks in a library playlist (or favorited songs).
func (c *Client) PlaylistTracks(ctx context.Context, playlistID string) ([]Track, error) {
	if playlistID == "__liked__" {
		return c.favoritedTracks(ctx)
	}
	var out []Track
	next := fmt.Sprintf("/v1/me/library/playlists/%s/tracks?limit=100&include=catalog", playlistID)
	for next != "" {
		b, err := c.do(ctx, http.MethodGet, next, nil)
		if err != nil {
			return nil, err
		}
		var resp libraryTracksResponse
		if err := json.Unmarshal(b, &resp); err != nil {
			return nil, err
		}
		for _, t := range resp.Data {
			out = append(out, t.toTrack())
		}
		next = resp.Next
	}
	return out, nil
}

func (c *Client) favoritedTracks(ctx context.Context) ([]Track, error) {
	var out []Track
	// Apple Music's library "songs" endpoint returns all songs added to the library.
	// True "favorites" require ratings or the newer Favorites API; we treat library songs as the closest analog.
	next := "/v1/me/library/songs?limit=100&include=catalog"
	for next != "" {
		b, err := c.do(ctx, http.MethodGet, next, nil)
		if err != nil {
			return nil, err
		}
		var resp libraryTracksResponse
		if err := json.Unmarshal(b, &resp); err != nil {
			return nil, err
		}
		for _, t := range resp.Data {
			out = append(out, t.toTrack())
		}
		next = resp.Next
	}
	return out, nil
}

type libraryTrack struct {
	ID         string `json:"id"`
	Attributes struct {
		Name       string `json:"name"`
		ArtistName string `json:"artistName"`
		AlbumName  string `json:"albumName"`
		ISRC       string `json:"isrc"`
		DurationMS int    `json:"durationInMillis"`
	} `json:"attributes"`
	Relationships struct {
		Catalog struct {
			Data []struct {
				ID         string `json:"id"`
				Attributes struct {
					ISRC string `json:"isrc"`
				} `json:"attributes"`
			} `json:"data"`
		} `json:"catalog"`
	} `json:"relationships"`
}

func (t libraryTrack) toTrack() Track {
	isrc := t.Attributes.ISRC
	if isrc == "" && len(t.Relationships.Catalog.Data) > 0 {
		isrc = t.Relationships.Catalog.Data[0].Attributes.ISRC
	}
	return Track{
		Title:    t.Attributes.Name,
		Artist:   t.Attributes.ArtistName,
		Album:    t.Attributes.AlbumName,
		ISRC:     isrc,
		Duration: t.Attributes.DurationMS / 1000,
	}
}

type libraryTracksResponse struct {
	Data []libraryTrack `json:"data"`
	Next string         `json:"next"`
}

// Track is a provider-agnostic track shape (mirrors spotifyclient.Track).
type Track struct {
	Title    string
	Artist   string
	Album    string
	ISRC     string
	Duration int
}

// SearchCatalogTrackID returns an Apple Music catalog song ID for the track,
// preferring ISRC; falls back to artist+title search.
func (c *Client) SearchCatalogTrackID(ctx context.Context, t Track) (string, error) {
	sf, err := c.Storefront(ctx)
	if err != nil {
		return "", err
	}
	if t.ISRC != "" {
		path := fmt.Sprintf("/v1/catalog/%s/songs?filter[isrc]=%s&limit=1", sf, url.QueryEscape(t.ISRC))
		if id, err := c.firstSongID(ctx, path); err == nil && id != "" {
			return id, nil
		}
	}
	q := t.Artist + " " + t.Title
	path := fmt.Sprintf("/v1/catalog/%s/search?types=songs&limit=1&term=%s", sf, url.QueryEscape(q))
	b, err := c.do(ctx, http.MethodGet, path, nil)
	if err != nil {
		return "", err
	}
	var resp struct {
		Results struct {
			Songs struct {
				Data []struct {
					ID string `json:"id"`
				} `json:"data"`
			} `json:"songs"`
		} `json:"results"`
	}
	if err := json.Unmarshal(b, &resp); err != nil {
		return "", err
	}
	if len(resp.Results.Songs.Data) == 0 {
		return "", nil
	}
	return resp.Results.Songs.Data[0].ID, nil
}

func (c *Client) firstSongID(ctx context.Context, path string) (string, error) {
	b, err := c.do(ctx, http.MethodGet, path, nil)
	if err != nil {
		return "", err
	}
	var resp struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &resp); err != nil {
		return "", err
	}
	if len(resp.Data) == 0 {
		return "", nil
	}
	return resp.Data[0].ID, nil
}

// CreatePlaylist creates an empty library playlist; returns its library ID.
func (c *Client) CreatePlaylist(ctx context.Context, name string) (string, error) {
	body := map[string]any{
		"attributes": map[string]any{
			"name":        name,
			"description": "Transferred from Spotify",
		},
	}
	b, _ := json.Marshal(body)
	out, err := c.do(ctx, http.MethodPost, "/v1/me/library/playlists", b)
	if err != nil {
		return "", err
	}
	var resp struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(out, &resp); err != nil {
		return "", err
	}
	if len(resp.Data) == 0 {
		return "", errors.New("apple music: empty playlist create response")
	}
	return resp.Data[0].ID, nil
}

// AddTracksToPlaylist adds catalog song IDs to a library playlist.
// If playlistID == "__liked__", adds the songs to the user's library instead.
func (c *Client) AddTracksToPlaylist(ctx context.Context, playlistID string, songIDs []string) error {
	if len(songIDs) == 0 {
		return nil
	}
	if playlistID == "__liked__" {
		// Add to library: POST /v1/me/library?ids[songs]=id1,id2
		for i := 0; i < len(songIDs); i += 25 {
			end := min(i+25, len(songIDs))
			path := "/v1/me/library?ids[songs]=" + url.QueryEscape(strings.Join(songIDs[i:end], ","))
			if _, err := c.do(ctx, http.MethodPost, path, nil); err != nil {
				return err
			}
		}
		return nil
	}
	type entry struct {
		ID   string `json:"id"`
		Type string `json:"type"`
	}
	for i := 0; i < len(songIDs); i += 100 {
		end := min(i+100, len(songIDs))
		chunk := songIDs[i:end]
		data := make([]entry, 0, len(chunk))
		for _, id := range chunk {
			data = append(data, entry{ID: id, Type: "songs"})
		}
		body, _ := json.Marshal(map[string]any{"data": data})
		path := fmt.Sprintf("/v1/me/library/playlists/%s/tracks", playlistID)
		if _, err := c.do(ctx, http.MethodPost, path, body); err != nil {
			return err
		}
	}
	return nil
}
