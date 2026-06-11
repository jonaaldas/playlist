package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"github.com/jonaaldas/playlist/internal/applemusic"
	"github.com/jonaaldas/playlist/internal/config"
	"github.com/jonaaldas/playlist/internal/spotifyclient"
	"github.com/jonaaldas/playlist/internal/transfer"
)

var (
	flagDirection    string
	flagPlaylists    []string
	flagAll          bool
	flagIncludeLiked bool
	flagYes          bool
)

var transferCmd = &cobra.Command{
	Use:   "transfer",
	Short: "Transfer playlists between Spotify and Apple Music",
	Long: `Run an interactive transfer. With flags you can run non-interactively:
  playlist transfer --direction spotify-to-apple --all
  playlist transfer --direction apple-to-spotify --playlists ID1,ID2 --liked`,
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load()
		if err != nil {
			return err
		}
		ctx := cmd.Context()

		dir, err := resolveDirection(flagDirection)
		if err != nil {
			return err
		}

		sp, err := spotifyclient.New(ctx, cfg)
		if err != nil {
			return err
		}
		am, err := applemusic.New(cfg)
		if err != nil {
			return err
		}

		jobs, err := pickJobs(ctx, dir, sp, am)
		if err != nil {
			return err
		}
		if len(jobs) == 0 {
			return errors.New("no playlists selected")
		}

		if !flagYes {
			fmt.Printf("\nAbout to transfer %d playlist(s) %s.\n", len(jobs), dir)
			for _, j := range jobs {
				fmt.Printf("  • %s\n", j.SourceName)
			}
			var ok bool
			if err := huh.NewConfirm().Title("Proceed?").Affirmative("Transfer").Negative("Cancel").Value(&ok).Run(); err != nil {
				return err
			}
			if !ok {
				return errors.New("cancelled")
			}
		}

		results, err := transfer.Run(ctx, dir, jobs, sp, am, os.Stdout)
		if err != nil {
			return err
		}
		printSummary(results)
		return nil
	},
}

func resolveDirection(flag string) (transfer.Direction, error) {
	switch flag {
	case "spotify-to-apple":
		return transfer.SpotifyToApple, nil
	case "apple-to-spotify":
		return transfer.AppleToSpotify, nil
	case "":
		var sel string
		err := huh.NewSelect[string]().
			Title("Pick transfer direction").
			Options(
				huh.NewOption("Spotify → Apple Music", "spotify-to-apple"),
				huh.NewOption("Apple Music → Spotify", "apple-to-spotify"),
			).
			Value(&sel).Run()
		if err != nil {
			return 0, err
		}
		return resolveDirection(sel)
	default:
		return 0, fmt.Errorf("unknown direction %q", flag)
	}
}

func pickJobs(ctx context.Context, dir transfer.Direction, sp *spotifyclient.Client, am *applemusic.Client) ([]transfer.Job, error) {
	type srcPlaylist struct {
		ID      string
		Name    string
		IsLiked bool
		Count   int
	}
	var src []srcPlaylist

	if dir == transfer.SpotifyToApple {
		pls, err := sp.UserPlaylists(ctx)
		if err != nil {
			return nil, err
		}
		for _, p := range pls {
			src = append(src, srcPlaylist{ID: p.ID, Name: p.Name, IsLiked: p.IsLiked, Count: p.TrackCount})
		}
	} else {
		pls, err := am.UserPlaylists(ctx)
		if err != nil {
			return nil, err
		}
		for _, p := range pls {
			src = append(src, srcPlaylist{ID: p.ID, Name: p.Name, IsLiked: p.IsLiked})
		}
	}

	// Non-interactive shortcuts
	if flagAll {
		jobs := make([]transfer.Job, 0, len(src))
		for _, p := range src {
			if p.IsLiked && !flagIncludeLiked {
				continue
			}
			jobs = append(jobs, transfer.Job{SourceID: p.ID, SourceName: p.Name, IsLiked: p.IsLiked})
		}
		return jobs, nil
	}
	if len(flagPlaylists) > 0 {
		wanted := map[string]bool{}
		for _, id := range flagPlaylists {
			wanted[id] = true
		}
		var jobs []transfer.Job
		for _, p := range src {
			if wanted[p.ID] {
				jobs = append(jobs, transfer.Job{SourceID: p.ID, SourceName: p.Name, IsLiked: p.IsLiked})
			}
		}
		if flagIncludeLiked {
			for _, p := range src {
				if p.IsLiked && !wanted[p.ID] {
					jobs = append(jobs, transfer.Job{SourceID: p.ID, SourceName: p.Name, IsLiked: true})
				}
			}
		}
		return jobs, nil
	}

	// Interactive multi-select
	opts := make([]huh.Option[string], 0, len(src))
	byID := map[string]srcPlaylist{}
	for _, p := range src {
		label := p.Name
		if p.Count > 0 {
			label = fmt.Sprintf("%s  (%d)", p.Name, p.Count)
		}
		if p.IsLiked {
			label = "★ " + label
		}
		opts = append(opts, huh.NewOption(label, p.ID))
		byID[p.ID] = p
	}
	var picked []string
	err := huh.NewMultiSelect[string]().
		Title("Select playlists to transfer (space to toggle, enter to confirm)").
		Description("Use ↑/↓ to navigate. ★ = Liked / Library Songs.").
		Options(opts...).
		Value(&picked).Run()
	if err != nil {
		return nil, err
	}
	jobs := make([]transfer.Job, 0, len(picked))
	for _, id := range picked {
		p := byID[id]
		jobs = append(jobs, transfer.Job{SourceID: p.ID, SourceName: p.Name, IsLiked: p.IsLiked})
	}
	return jobs, nil
}

func printSummary(results []transfer.Result) {
	fmt.Println()
	fmt.Println("──── Summary ────")
	var totalMatched, totalTotal, totalMissing int
	for _, r := range results {
		if r.Err != nil {
			fmt.Printf("  ✗ %s: %v\n", r.Playlist, r.Err)
			continue
		}
		fmt.Printf("  ✓ %s — %d/%d matched (%d missing)\n", r.Playlist, r.Matched, r.Total, len(r.Missing))
		totalMatched += r.Matched
		totalTotal += r.Total
		totalMissing += len(r.Missing)
	}
	fmt.Printf("\nTotal: %d/%d matched. %d missing.\n", totalMatched, totalTotal, totalMissing)
	for _, r := range results {
		if len(r.Missing) == 0 {
			continue
		}
		fmt.Printf("\nMissing from %q:\n", r.Playlist)
		for _, m := range r.Missing {
			fmt.Println("  - " + m)
		}
	}
}

func init() {
	transferCmd.Flags().StringVar(&flagDirection, "direction", "", "spotify-to-apple | apple-to-spotify")
	transferCmd.Flags().StringSliceVar(&flagPlaylists, "playlists", nil, "comma-separated source playlist IDs")
	transferCmd.Flags().BoolVar(&flagAll, "all", false, "transfer all playlists in the source account")
	transferCmd.Flags().BoolVar(&flagIncludeLiked, "liked", false, "include Liked/Library Songs")
	transferCmd.Flags().BoolVarP(&flagYes, "yes", "y", false, "skip confirmation prompt")
	rootCmd.AddCommand(transferCmd)
}
