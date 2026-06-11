package transfer

import (
	"context"
	"fmt"
	"io"

	"github.com/jonaaldas/playlist/internal/applemusic"
	"github.com/jonaaldas/playlist/internal/spotifyclient"
)

// Direction encodes which way music flows.
type Direction int

const (
	SpotifyToApple Direction = iota
	AppleToSpotify
)

func (d Direction) String() string {
	if d == SpotifyToApple {
		return "Spotify → Apple Music"
	}
	return "Apple Music → Spotify"
}

// Job describes a single source playlist to transfer.
type Job struct {
	SourceID   string
	SourceName string
	IsLiked    bool
}

// Result summarizes the outcome of transferring one playlist.
type Result struct {
	Playlist string
	Matched  int
	Missing  []string // "Artist - Title" lines that we couldn't find
	Total    int
	DestID   string
	Err      error
}

// Run transfers all jobs in the chosen direction.
func Run(
	ctx context.Context,
	dir Direction,
	jobs []Job,
	sp *spotifyclient.Client,
	am *applemusic.Client,
	out io.Writer,
) ([]Result, error) {
	results := make([]Result, 0, len(jobs))
	for _, j := range jobs {
		fmt.Fprintf(out, "▶ Transferring: %s\n", j.SourceName)
		var r Result
		switch dir {
		case SpotifyToApple:
			r = transferSpotifyToApple(ctx, j, sp, am, out)
		case AppleToSpotify:
			r = transferAppleToSpotify(ctx, j, am, sp, out)
		}
		results = append(results, r)
		if r.Err != nil {
			fmt.Fprintf(out, "  ✗ failed: %v\n", r.Err)
			continue
		}
		fmt.Fprintf(out, "  ✓ %d/%d matched. %d missing.\n", r.Matched, r.Total, len(r.Missing))
	}
	return results, nil
}

func transferSpotifyToApple(
	ctx context.Context,
	job Job,
	sp *spotifyclient.Client,
	am *applemusic.Client,
	out io.Writer,
) Result {
	r := Result{Playlist: job.SourceName}
	tracks, err := sp.PlaylistTracks(ctx, job.SourceID)
	if err != nil {
		r.Err = fmt.Errorf("read spotify tracks: %w", err)
		return r
	}
	r.Total = len(tracks)
	if r.Total == 0 {
		return r
	}

	var destID string
	if job.IsLiked {
		destID = "__liked__"
	} else {
		id, err := am.CreatePlaylist(ctx, job.SourceName)
		if err != nil {
			r.Err = fmt.Errorf("create apple playlist: %w", err)
			return r
		}
		destID = id
	}
	r.DestID = destID

	songIDs := make([]string, 0, len(tracks))
	for i, t := range tracks {
		if i%20 == 0 && i > 0 {
			fmt.Fprintf(out, "    matched %d/%d…\n", i, r.Total)
		}
		amTrack := applemusic.Track{Title: t.Title, Artist: t.Artist, Album: t.Album, ISRC: t.ISRC, Duration: t.Duration}
		id, err := am.SearchCatalogTrackID(ctx, amTrack)
		if err != nil || id == "" {
			r.Missing = append(r.Missing, fmt.Sprintf("%s - %s", t.Artist, t.Title))
			continue
		}
		songIDs = append(songIDs, id)
	}
	r.Matched = len(songIDs)
	if err := am.AddTracksToPlaylist(ctx, destID, songIDs); err != nil {
		r.Err = fmt.Errorf("add to apple playlist: %w", err)
	}
	return r
}

func transferAppleToSpotify(
	ctx context.Context,
	job Job,
	am *applemusic.Client,
	sp *spotifyclient.Client,
	out io.Writer,
) Result {
	r := Result{Playlist: job.SourceName}
	tracks, err := am.PlaylistTracks(ctx, job.SourceID)
	if err != nil {
		r.Err = fmt.Errorf("read apple tracks: %w", err)
		return r
	}
	r.Total = len(tracks)
	if r.Total == 0 {
		return r
	}

	var destID string
	if job.IsLiked {
		destID = "__liked__"
	} else {
		id, err := sp.CreatePlaylist(ctx, job.SourceName)
		if err != nil {
			r.Err = fmt.Errorf("create spotify playlist: %w", err)
			return r
		}
		destID = id
	}
	r.DestID = destID

	uris := make([]string, 0, len(tracks))
	for i, t := range tracks {
		if i%20 == 0 && i > 0 {
			fmt.Fprintf(out, "    matched %d/%d…\n", i, r.Total)
		}
		spTrack := spotifyclient.Track{Title: t.Title, Artist: t.Artist, Album: t.Album, ISRC: t.ISRC, Duration: t.Duration}
		uri, err := sp.SearchTrack(ctx, spTrack)
		if err != nil || uri == "" {
			r.Missing = append(r.Missing, fmt.Sprintf("%s - %s", t.Artist, t.Title))
			continue
		}
		uris = append(uris, uri)
	}
	r.Matched = len(uris)
	if err := sp.AddTracks(ctx, destID, uris); err != nil {
		r.Err = fmt.Errorf("add to spotify playlist: %w", err)
	}
	return r
}
