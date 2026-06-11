package applemusic

import (
	"bufio"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/jonaaldas/playlist/internal/config"
)

// MintDeveloperToken creates an Apple Music developer token (ES256 JWT)
// valid for 30 days, using the credentials in cfg.
func MintDeveloperToken(cfg *config.Config) (string, time.Time, error) {
	if cfg.AppleTeamID == "" || cfg.AppleKeyID == "" || cfg.ApplePrivateKey == "" {
		return "", time.Time{}, errors.New("apple developer credentials missing (run: playlist login apple)")
	}
	pem := cfg.ApplePrivateKey
	if strings.HasPrefix(pem, "@") {
		b, err := os.ReadFile(strings.TrimPrefix(pem, "@"))
		if err != nil {
			return "", time.Time{}, fmt.Errorf("read apple private key: %w", err)
		}
		pem = string(b)
	}
	key, err := parseECPrivateKey([]byte(pem))
	if err != nil {
		return "", time.Time{}, err
	}
	now := time.Now()
	exp := now.Add(30 * 24 * time.Hour)
	tok := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.MapClaims{
		"iss": cfg.AppleTeamID,
		"iat": now.Unix(),
		"exp": exp.Unix(),
	})
	tok.Header["kid"] = cfg.AppleKeyID
	s, err := tok.SignedString(key)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("sign apple jwt: %w", err)
	}
	return s, exp, nil
}

func parseECPrivateKey(pemBytes []byte) (interface{}, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return nil, errors.New("apple private key is not valid PEM")
	}
	if k, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		return k, nil
	}
	if k, err := x509.ParseECPrivateKey(block.Bytes); err == nil {
		return k, nil
	}
	return nil, errors.New("unable to parse Apple private key (expected PKCS8 or EC)")
}

// RunInteractiveSetup prompts for Apple developer credentials and runs the
// local MusicKit helper to capture the music-user-token.
func RunInteractiveSetup(cfg *config.Config) error {
	r := bufio.NewReader(os.Stdin)

	prompt := func(label, current string) string {
		shown := current
		if shown != "" {
			shown = " [current set]"
		}
		fmt.Printf("%s%s: ", label, shown)
		line, _ := r.ReadString('\n')
		line = strings.TrimSpace(line)
		if line == "" {
			return current
		}
		return line
	}

	fmt.Println("Apple Music setup. Find these in your Apple Developer account:")
	fmt.Println("  https://developer.apple.com/account/resources/authkeys/list")
	fmt.Println()
	cfg.AppleTeamID = prompt("Apple Team ID (10 chars)", cfg.AppleTeamID)
	cfg.AppleKeyID = prompt("MusicKit Key ID (10 chars)", cfg.AppleKeyID)
	cfg.ApplePrivateKey = prompt("Private key path (prefix with @) or paste PEM single-line", cfg.ApplePrivateKey)

	devTok, exp, err := MintDeveloperToken(cfg)
	if err != nil {
		return err
	}
	cfg.AppleDeveloperToken = devTok
	cfg.AppleDeveloperTokenExpiresAt = exp

	mut, err := captureMusicUserToken(devTok)
	if err != nil {
		return err
	}
	cfg.AppleMusicUserToken = mut
	if err := cfg.Save(); err != nil {
		return err
	}
	fmt.Println("Apple Music authentication saved.")
	return nil
}

// captureMusicUserToken serves a local MusicKit JS page, opens it in the
// browser so the user can sign in, then receives the resulting MUT via POST.
func captureMusicUserToken(developerToken string) (string, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	defer listener.Close()
	port := listener.Addr().(*net.TCPAddr).Port
	addr := fmt.Sprintf("http://127.0.0.1:%d", port)

	mux := http.NewServeMux()
	resultCh := make(chan string, 1)
	errCh := make(chan error, 1)

	page := strings.ReplaceAll(musicKitHTML, "__DEV_TOKEN__", developerToken)

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(page))
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		_ = r.ParseForm()
		tok := r.FormValue("musicUserToken")
		if tok == "" {
			errCh <- errors.New("empty music-user-token from MusicKit")
			http.Error(w, "missing token", http.StatusBadRequest)
			return
		}
		resultCh <- tok
		_, _ = w.Write([]byte("ok"))
	})

	srv := &http.Server{Handler: mux}
	go srv.Serve(listener)
	defer srv.Close()

	fmt.Println("Opening browser to authorize Apple Music…")
	fmt.Println("If it doesn't open, visit:")
	fmt.Println("  " + addr)
	_ = openBrowser(addr)

	select {
	case t := <-resultCh:
		return t, nil
	case e := <-errCh:
		return "", e
	case <-time.After(5 * time.Minute):
		return "", errors.New("timed out waiting for Apple Music authorization")
	}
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

const musicKitHTML = `<!doctype html>
<html><head>
<meta charset="utf-8">
<title>Apple Music Authorization</title>
<style>
  body { font-family: -apple-system, system-ui, sans-serif; padding: 2rem; max-width: 36rem; margin: auto; }
  button { font-size: 1rem; padding: .75rem 1.25rem; border-radius: .5rem; border: 0; background: #fa233b; color: white; cursor: pointer; }
  pre { background: #f3f3f3; padding: 1rem; border-radius: .5rem; overflow: auto; }
</style>
</head><body>
<h1>Authorize Apple Music</h1>
<p>Click below, sign in with your Apple ID, and approve access. This window will close itself when done.</p>
<button id="go">Sign in to Apple Music</button>
<p id="status"></p>
<script src="https://js-cdn.music.apple.com/musickit/v3/musickit.js" data-web-components async></script>
<script>
document.addEventListener('musickitloaded', async () => {
  try {
    await MusicKit.configure({
      developerToken: '__DEV_TOKEN__',
      app: { name: 'playlist-cli', build: '1.0' }
    });
  } catch (e) { document.getElementById('status').textContent = 'configure error: ' + e; }
});
document.getElementById('go').onclick = async () => {
  const music = MusicKit.getInstance();
  try {
    await music.authorize();
    const mut = music.musicUserToken;
    const body = new URLSearchParams({ musicUserToken: mut });
    await fetch('/token', { method: 'POST', body });
    document.getElementById('status').textContent = 'Done — you can close this tab.';
    setTimeout(() => window.close(), 1500);
  } catch (e) {
    document.getElementById('status').textContent = 'error: ' + e;
  }
};
</script>
</body></html>`
