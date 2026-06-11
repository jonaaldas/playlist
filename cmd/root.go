package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"
)

// Build information. Overridden at build time via -ldflags, e.g.:
//
//	go build -ldflags "-X github.com/jonaaldas/playlist/cmd.version=1.2.3"
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

var rootCmd = &cobra.Command{
	Use:   "playlist",
	Short: "Transfer playlists between Spotify and Apple Music",
	Long: `playlist is a CLI to move playlists (and liked songs) between
Spotify and Apple Music in either direction.

Quick start:
  playlist login spotify     # OAuth Spotify in your browser
  playlist login apple       # configure Apple Music credentials
  playlist transfer          # interactive picker
`,
	Version: fmt.Sprintf("%s (commit %s, built %s)", version, commit, date),
	// We print errors ourselves in Execute and don't want a usage dump on
	// runtime failures (only on actual flag/arg misuse, which Cobra still shows).
	SilenceErrors: true,
	SilenceUsage:  true,
}

// Execute runs the root command with a context that is cancelled on
// SIGINT/SIGTERM, so long transfers abort cleanly on Ctrl-C.
func Execute() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := rootCmd.ExecuteContext(ctx); err != nil {
		if errors.Is(err, context.Canceled) {
			fmt.Fprintln(os.Stderr, "Aborted.")
			os.Exit(130) // 128 + SIGINT
		}
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}
