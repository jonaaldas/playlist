package cmd

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/jonaaldas/playlist/internal/applemusic"
	"github.com/jonaaldas/playlist/internal/config"
	"github.com/jonaaldas/playlist/internal/spotifyclient"
)

var playlistsCmd = &cobra.Command{
	Use:   "playlists [spotify|apple]",
	Short: "List playlists from a provider",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load()
		if err != nil {
			return err
		}
		ctx := cmd.Context()
		switch args[0] {
		case "spotify":
			return listSpotify(ctx, cfg)
		case "apple":
			return listApple(ctx, cfg)
		default:
			return fmt.Errorf("unknown provider %q", args[0])
		}
	},
}

func listSpotify(ctx context.Context, cfg *config.Config) error {
	c, err := spotifyclient.New(ctx, cfg)
	if err != nil {
		return err
	}
	pls, err := c.UserPlaylists(ctx)
	if err != nil {
		return err
	}
	for _, p := range pls {
		fmt.Printf("%s  (%d tracks)  %s\n", p.ID, p.TrackCount, p.Name)
	}
	return nil
}

func listApple(ctx context.Context, cfg *config.Config) error {
	c, err := applemusic.New(cfg)
	if err != nil {
		return err
	}
	pls, err := c.UserPlaylists(ctx)
	if err != nil {
		return err
	}
	for _, p := range pls {
		fmt.Printf("%s  %s\n", p.ID, p.Name)
	}
	return nil
}

func init() {
	rootCmd.AddCommand(playlistsCmd)
}
