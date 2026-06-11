package spotifyclient

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"runtime"

	"golang.org/x/oauth2"

	"github.com/jonaaldas/playlist/internal/config"
)

// resolveCreds returns the Spotify client id/secret, preferring env vars
// and falling back to values persisted in config.
func resolveCreds(cfg *config.Config) (string, string) {
	id := os.Getenv(envClientID)
	if id == "" && cfg != nil {
		id = cfg.SpotifyClientID
	}
	secret := os.Getenv(envClientSec)
	if secret == "" && cfg != nil {
		secret = cfg.SpotifyClientSecret
	}
	return id, secret
}

const (
	envClientID     = "SPOTIFY_CLIENT_ID"
	envClientSec    = "SPOTIFY_CLIENT_SECRET"
	defaultRedirect = "http://127.0.0.1:8123/callback"
)

// Scopes requested for full playlist + library management.
var scopes = []string{
	"playlist-read-private",
	"playlist-read-collaborative",
	"playlist-modify-private",
	"playlist-modify-public",
	"user-library-read",
	"user-library-modify",
}

// RunOAuth performs the Spotify Authorization Code flow with a local
// loopback callback and returns the resulting token. If cfg already has
// persisted client credentials they are used as a fallback when env vars
// are unset.
func RunOAuth(ctx context.Context, cfg *config.Config) (*oauth2.Token, error) {
	clientID, clientSecret := resolveCreds(cfg)
	if clientID == "" || clientSecret == "" {
		return nil, fmt.Errorf(
			"set %s and %s env vars (create app at https://developer.spotify.com/dashboard, add redirect %s)",
			envClientID, envClientSec, defaultRedirect,
		)
	}

	redirect := os.Getenv("SPOTIFY_REDIRECT_URI")
	if redirect == "" {
		redirect = defaultRedirect
	}
	u, err := url.Parse(redirect)
	if err != nil {
		return nil, fmt.Errorf("invalid redirect: %w", err)
	}

	oauthCfg := &oauth2.Config{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		Scopes:       scopes,
		RedirectURL:  redirect,
		Endpoint: oauth2.Endpoint{
			AuthURL:  "https://accounts.spotify.com/authorize",
			TokenURL: "https://accounts.spotify.com/api/token",
		},
	}

	state, err := randomState()
	if err != nil {
		return nil, err
	}

	listener, err := net.Listen("tcp", u.Host)
	if err != nil {
		return nil, fmt.Errorf("listen on %s: %w (is the redirect URI configured in your Spotify app?)", u.Host, err)
	}
	defer listener.Close()

	codeCh := make(chan string, 1)
	errCh := make(chan error, 1)
	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != u.Path {
				http.NotFound(w, r)
				return
			}
			q := r.URL.Query()
			if e := q.Get("error"); e != "" {
				errCh <- fmt.Errorf("spotify returned error: %s", e)
				fmt.Fprintln(w, "Authentication failed. You can close this tab.")
				return
			}
			if q.Get("state") != state {
				errCh <- errors.New("state mismatch")
				http.Error(w, "state mismatch", http.StatusBadRequest)
				return
			}
			codeCh <- q.Get("code")
			fmt.Fprintln(w, "Spotify authentication complete. You can close this tab.")
		}),
	}
	go srv.Serve(listener)
	defer srv.Shutdown(context.Background())

	authURL := oauthCfg.AuthCodeURL(state, oauth2.AccessTypeOffline, oauth2.SetAuthURLParam("show_dialog", "true"))
	fmt.Println("Opening browser for Spotify authorization…")
	fmt.Println("If it doesn't open, visit:")
	fmt.Println("  " + authURL)
	_ = openBrowser(authURL)

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case err := <-errCh:
		return nil, err
	case code := <-codeCh:
		return oauthCfg.Exchange(ctx, code)
	}
}

func randomState() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func openBrowser(u string) error {
	var cmd string
	var args []string
	switch runtime.GOOS {
	case "darwin":
		cmd = "open"
	case "windows":
		cmd = "rundll32"
		args = []string{"url.dll,FileProtocolHandler"}
	default:
		cmd = "xdg-open"
	}
	args = append(args, u)
	return exec.Command(cmd, args...).Start()
}
