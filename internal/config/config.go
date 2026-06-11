package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/oauth2"
)

// Config holds persisted tokens and credentials needed across runs.
type Config struct {
	SpotifyClientID     string        `json:"spotify_client_id,omitempty"`
	SpotifyClientSecret string        `json:"spotify_client_secret,omitempty"`
	SpotifyToken        *oauth2.Token `json:"spotify_token,omitempty"`

	// Apple Music developer credentials (used to mint the developer JWT).
	AppleTeamID     string `json:"apple_team_id,omitempty"`
	AppleKeyID      string `json:"apple_key_id,omitempty"`
	ApplePrivateKey string `json:"apple_private_key,omitempty"` // raw PEM, or path with leading '@'

	// Music User Token obtained via MusicKit JS (cannot be obtained in pure CLI).
	AppleMusicUserToken string `json:"apple_music_user_token,omitempty"`

	// Cached developer token + expiry to avoid re-minting every call.
	AppleDeveloperToken          string    `json:"apple_developer_token,omitempty"`
	AppleDeveloperTokenExpiresAt time.Time `json:"apple_developer_token_expires_at,omitempty"`
}

// Path returns the absolute path to the config file.
func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "playlist-cli", "config.json"), nil
}

// Load reads the config from disk. Returns empty config if not found.
func Load() (*Config, error) {
	p, err := Path()
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &Config{}, nil
		}
		return nil, err
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	return &c, nil
}

// Save persists config to disk with 0600 permissions.
func (c *Config) Save() error {
	p, err := Path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o600)
}
