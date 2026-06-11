package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/jonaaldas/playlist/internal/applemusic"
	"github.com/jonaaldas/playlist/internal/config"
)

var verifyAppleCmd = &cobra.Command{
	Use:    "verify-apple-jwt",
	Short:  "Mint the Apple developer JWT to confirm credentials parse",
	Hidden: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load()
		if err != nil {
			return err
		}
		tok, exp, err := applemusic.MintDeveloperToken(cfg)
		if err != nil {
			return err
		}
		fmt.Printf("JWT minted, expires %s\n", exp.Format("2006-01-02 15:04:05"))
		fmt.Printf("Length: %d chars\n", len(tok))
		return nil
	},
}

func init() {
	rootCmd.AddCommand(verifyAppleCmd)
}
