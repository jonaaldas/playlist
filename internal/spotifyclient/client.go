package spotifyclient

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	spotifylib "github.com/zmb3/spotify/v2"
	"golang.org/x/oauth2"

	"github.com/jonaaldas/playlist/internal/config"
)

// Client wraps the Spotify Web API client with a token-aware refresher.
type Client struct {
	api  *spotifylib.Client
	http *http.Client
	cfg  *config.Config
}

// New builds a client using the saved OAuth token; refreshes if expired.
func New(ctx context.Context, cfg *config.Config) (*Client, error) {
	if cfg.SpotifyToken == nil {
		return nil, errors.New("not logged in to Spotify (run: playlist login spotify)")
	}
	clientID, clientSecret := resolveCreds(cfg)
	if clientID == "" || clientSecret == "" {
		return nil, fmt.Errorf("missing Spotify credentials: set %s and %s env vars, or run `playlist login spotify` to persist them", envClientID, envClientSec)
	}
	if cfg.SpotifyClientID != clientID || cfg.SpotifyClientSecret != clientSecret {
		cfg.SpotifyClientID = clientID
		cfg.SpotifyClientSecret = clientSecret
		_ = cfg.Save()
	}
	oauthCfg := &oauth2.Config{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		Endpoint: oauth2.Endpoint{
			TokenURL: "https://accounts.spotify.com/api/token",
		},
	}
	src := oauthCfg.TokenSource(ctx, cfg.SpotifyToken)
	// Persist refreshed token if it changed.
	newTok, err := src.Token()
	if err != nil {
		return nil, fmt.Errorf("refresh spotify token: %w", err)
	}
	if newTok.AccessToken != cfg.SpotifyToken.AccessToken {
		cfg.SpotifyToken = newTok
		_ = cfg.Save()
	}
	httpClient := oauth2.NewClient(ctx, src)
	// WithRetry makes the client automatically wait out HTTP 429 rate limits
	// (honoring the Retry-After header) instead of failing the transfer.
	api := spotifylib.New(httpClient, spotifylib.WithRetry(true))
	return &Client{api: api, http: httpClient, cfg: cfg}, nil
}

// Playlist is a provider-agnostic playlist summary.
type Playlist struct {
	ID         string
	Name       string
	TrackCount int
	IsLiked    bool // synthetic playlist representing Liked Songs
}

// Track is a provider-agnostic track for matching across services.
type Track struct {
	Title    string
	Artist   string
	Album    string
	ISRC     string
	Duration int // seconds
}

// UserPlaylists returns the current user's owned + followed playlists,
// prepended by a synthetic "Liked Songs" entry.
func (c *Client) UserPlaylists(ctx context.Context) ([]Playlist, error) {
	out := []Playlist{{ID: "__liked__", Name: "Liked Songs", IsLiked: true}}
	limit := 50
	offset := 0
	for {
		page, err := c.api.CurrentUsersPlaylists(ctx,
			spotifylib.Limit(limit),
			spotifylib.Offset(offset),
		)
		if err != nil {
			return nil, err
		}
		for _, p := range page.Playlists {
			out = append(out, Playlist{
				ID:         string(p.ID),
				Name:       p.Name,
				TrackCount: int(p.Tracks.Total),
			})
		}
		offset += len(page.Playlists)
		if offset >= int(page.Total) || len(page.Playlists) == 0 {
			break
		}
	}
	return out, nil
}

// PlaylistTracks returns all tracks for the given playlist (or liked songs).
func (c *Client) PlaylistTracks(ctx context.Context, playlistID string) ([]Track, error) {
	if playlistID == "__liked__" {
		return c.likedTracks(ctx)
	}
	var out []Track
	limit := 100
	offset := 0
	for {
		page, err := c.api.GetPlaylistItems(ctx, spotifylib.ID(playlistID),
			spotifylib.Limit(limit),
			spotifylib.Offset(offset),
		)
		if err != nil {
			return nil, err
		}
		for _, item := range page.Items {
			if item.Track.Track == nil {
				continue
			}
			out = append(out, fromSpotifyTrack(item.Track.Track))
		}
		offset += len(page.Items)
		if offset >= int(page.Total) || len(page.Items) == 0 {
			break
		}
	}
	return out, nil
}

func (c *Client) likedTracks(ctx context.Context) ([]Track, error) {
	var out []Track
	limit := 50
	offset := 0
	for {
		page, err := c.api.CurrentUsersTracks(ctx,
			spotifylib.Limit(limit),
			spotifylib.Offset(offset),
		)
		if err != nil {
			return nil, err
		}
		for _, item := range page.Tracks {
			out = append(out, fromSpotifyTrack(&item.FullTrack))
		}
		offset += len(page.Tracks)
		if offset >= int(page.Total) || len(page.Tracks) == 0 {
			break
		}
	}
	return out, nil
}

func fromSpotifyTrack(t *spotifylib.FullTrack) Track {
	artist := ""
	if len(t.Artists) > 0 {
		artist = t.Artists[0].Name
	}
	isrc := ""
	if v, ok := t.ExternalIDs["isrc"]; ok {
		isrc = v
	}
	return Track{
		Title:    t.Name,
		Artist:   artist,
		Album:    t.Album.Name,
		ISRC:     isrc,
		Duration: int(t.Duration / 1000),
	}
}

// SearchTrack looks up a track on Spotify, preferring ISRC matches.
// Returns the Spotify track URI, or empty string if not found.
func (c *Client) SearchTrack(ctx context.Context, t Track) (string, error) {
	if t.ISRC != "" {
		res, err := c.api.Search(ctx, "isrc:"+t.ISRC, spotifylib.SearchTypeTrack, spotifylib.Limit(1))
		if err == nil && res.Tracks != nil && len(res.Tracks.Tracks) > 0 {
			return string(res.Tracks.Tracks[0].URI), nil
		}
	}
	q := fmt.Sprintf("track:%q artist:%q", t.Title, t.Artist)
	res, err := c.api.Search(ctx, q, spotifylib.SearchTypeTrack, spotifylib.Limit(1))
	if err != nil {
		return "", err
	}
	if res.Tracks == nil || len(res.Tracks.Tracks) == 0 {
		return "", nil
	}
	return string(res.Tracks.Tracks[0].URI), nil
}

// CreatePlaylist creates a new private playlist for the current user.
func (c *Client) CreatePlaylist(ctx context.Context, name string) (string, error) {
	u, err := c.api.CurrentUser(ctx)
	if err != nil {
		return "", err
	}
	p, err := c.api.CreatePlaylistForUser(ctx, u.ID, name, "Transferred from Apple Music", false, false)
	if err != nil {
		return "", err
	}
	return string(p.ID), nil
}

// AddTracks appends tracks (URIs) to a playlist, batching to 100 per call.
// If playlistID == "__liked__", adds to the user's saved tracks instead.
func (c *Client) AddTracks(ctx context.Context, playlistID string, uris []string) error {
	if len(uris) == 0 {
		return nil
	}
	if playlistID == "__liked__" {
		ids := make([]spotifylib.ID, 0, len(uris))
		for _, u := range uris {
			ids = append(ids, spotifylib.ID(stripURIPrefix(u)))
		}
		for i := 0; i < len(ids); i += 50 {
			end := min(i+50, len(ids))
			if err := c.api.AddTracksToLibrary(ctx, ids[i:end]...); err != nil {
				return err
			}
		}
		return nil
	}
	ids := make([]spotifylib.ID, 0, len(uris))
	for _, u := range uris {
		ids = append(ids, spotifylib.ID(stripURIPrefix(u)))
	}
	for i := 0; i < len(ids); i += 100 {
		end := min(i+100, len(ids))
		if _, err := c.api.AddTracksToPlaylist(ctx, spotifylib.ID(playlistID), ids[i:end]...); err != nil {
			return err
		}
	}
	return nil
}

// LikedTrack identifies a single saved track for artist-based filtering.
type LikedTrack struct {
	ID      string
	Title   string
	Artists []string
}

// LikedTracksByArtist returns all Liked Songs where any track artist
// matches name (case-insensitive, exact match after trimming).
func (c *Client) LikedTracksByArtist(ctx context.Context, name string) ([]LikedTrack, error) {
	target := strings.ToLower(strings.TrimSpace(name))
	if target == "" {
		return nil, errors.New("artist name is empty")
	}
	var out []LikedTrack
	limit := 50
	offset := 0
	for {
		page, err := c.api.CurrentUsersTracks(ctx,
			spotifylib.Limit(limit),
			spotifylib.Offset(offset),
		)
		if err != nil {
			return nil, err
		}
		for _, item := range page.Tracks {
			t := item.FullTrack
			names := make([]string, 0, len(t.Artists))
			match := false
			for _, a := range t.Artists {
				names = append(names, a.Name)
				if strings.EqualFold(strings.TrimSpace(a.Name), target) {
					match = true
				}
			}
			if !match {
				continue
			}
			out = append(out, LikedTrack{
				ID:      string(t.ID),
				Title:   t.Name,
				Artists: names,
			})
		}
		offset += len(page.Tracks)
		if offset >= int(page.Total) || len(page.Tracks) == 0 {
			break
		}
	}
	return out, nil
}

// RemoveLikedTracks removes the given track IDs from Liked Songs via the
// post-Feb-2026 generic library endpoint (`DELETE /v1/me/library?uris=…`),
// batched at 40 per call (the new endpoint's maximum). The old per-type
// endpoint (`DELETE /v1/me/tracks`) silently returns 403 for Dev Mode apps.
// Note: Spotify wants the URIs as a query parameter, not a request body.
func (c *Client) RemoveLikedTracks(ctx context.Context, trackIDs []string) error {
	if len(trackIDs) == 0 {
		return nil
	}
	const batch = 40
	for i := 0; i < len(trackIDs); i += batch {
		end := min(i+batch, len(trackIDs))
		uris := make([]string, 0, end-i)
		for _, id := range trackIDs[i:end] {
			uris = append(uris, "spotify:track:"+id)
		}
		q := url.Values{}
		q.Set("uris", strings.Join(uris, ","))
		reqURL := "https://api.spotify.com/v1/me/library?" + q.Encode()

		for attempt := 0; ; attempt++ {
			req, err := http.NewRequestWithContext(ctx, http.MethodDelete, reqURL, nil)
			if err != nil {
				return err
			}
			resp, err := c.http.Do(req)
			if err != nil {
				return err
			}
			respBody, _ := io.ReadAll(resp.Body)
			resp.Body.Close()

			if resp.StatusCode == http.StatusTooManyRequests && attempt < maxRateLimitRetries {
				if err := waitRetryAfter(ctx, resp.Header.Get("Retry-After")); err != nil {
					return err
				}
				continue
			}
			if resp.StatusCode < 200 || resp.StatusCode >= 300 {
				return fmt.Errorf("spotify DELETE /me/library: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
			}
			break
		}
	}
	return nil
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

func stripURIPrefix(uri string) string {
	const p = "spotify:track:"
	if len(uri) > len(p) && uri[:len(p)] == p {
		return uri[len(p):]
	}
	return uri
}
