package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/jonaaldas/playlist/internal/applemusic"
	"github.com/jonaaldas/playlist/internal/config"
	"github.com/jonaaldas/playlist/internal/spotifyclient"
)

var loginCmd = &cobra.Command{
	Use:   "login [spotify|apple]",
	Short: "Authenticate with a music service",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load()
		if err != nil {
			return err
		}
		switch args[0] {
		case "spotify":
			if id := os.Getenv("SPOTIFY_CLIENT_ID"); id != "" {
				cfg.SpotifyClientID = id
			}
			if sec := os.Getenv("SPOTIFY_CLIENT_SECRET"); sec != "" {
				cfg.SpotifyClientSecret = sec
			}
			tok, err := spotifyclient.RunOAuth(cmd.Context(), cfg)
			if err != nil {
				return err
			}
			cfg.SpotifyToken = tok
			if err := cfg.Save(); err != nil {
				return err
			}
			fmt.Println("Spotify authentication saved.")
			return nil
		case "apple":
			return applemusic.RunInteractiveSetup(cfg)
		default:
			return fmt.Errorf("unknown provider %q (use spotify or apple)", args[0])
		}
	},
}

func init() {
	rootCmd.AddCommand(loginCmd)
}
