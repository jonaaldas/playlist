package cmd

import (
	"errors"
	"fmt"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"github.com/jonaaldas/playlist/internal/config"
	"github.com/jonaaldas/playlist/internal/spotifyclient"
)

var flagRemoveYes bool

var removeArtistCmd = &cobra.Command{
	Use:   "remove-artist <artist>",
	Short: "Remove all Liked Songs by a given artist on Spotify",
	Long: `Scans Spotify Liked Songs and removes every track where any artist
matches the given name (case-insensitive, exact match).

Defaults to dry-run; pass --yes to actually delete.

Example:
  playlist remove-artist "Manu Chao"
  playlist remove-artist "Manu Chao" --yes`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		artist := strings.TrimSpace(args[0])
		if artist == "" {
			return errors.New("artist name is empty")
		}

		cfg, err := config.Load()
		if err != nil {
			return err
		}
		ctx := cmd.Context()

		sp, err := spotifyclient.New(ctx, cfg)
		if err != nil {
			return err
		}

		fmt.Printf("Scanning Liked Songs for tracks by %q…\n", artist)
		matches, err := sp.LikedTracksByArtist(ctx, artist)
		if err != nil {
			return err
		}
		if len(matches) == 0 {
			fmt.Println("No matching tracks found.")
			return nil
		}

		fmt.Printf("\nFound %d track(s):\n", len(matches))
		for _, t := range matches {
			fmt.Printf("  • %s — %s\n", strings.Join(t.Artists, ", "), t.Title)
		}

		if !flagRemoveYes {
			var ok bool
			prompt := fmt.Sprintf("Remove these %d track(s) from Liked Songs?", len(matches))
			if err := huh.NewConfirm().Title(prompt).Affirmative("Remove").Negative("Cancel").Value(&ok).Run(); err != nil {
				return err
			}
			if !ok {
				return errors.New("cancelled")
			}
		}

		ids := make([]string, 0, len(matches))
		for _, t := range matches {
			ids = append(ids, t.ID)
		}
		if err := sp.RemoveLikedTracks(ctx, ids); err != nil {
			return err
		}
		fmt.Printf("Removed %d track(s) from Liked Songs.\n", len(matches))
		return nil
	},
}

func init() {
	removeArtistCmd.Flags().BoolVarP(&flagRemoveYes, "yes", "y", false, "skip confirmation prompt")
	rootCmd.AddCommand(removeArtistCmd)
}
