# playlist

A small Go + Cobra CLI that moves playlists (and liked / library songs) between
**Spotify** and **Apple Music**, in either direction.

```
playlist login spotify        # OAuth in your browser
playlist login apple          # configure Apple Music
playlist transfer             # interactive picker
```

## Features

- Two-way transfer: **Spotify → Apple Music** and **Apple Music → Spotify**
- Interactive multi-select playlist picker (space to toggle, enter to confirm)
- `--all` to copy every playlist at once
- `--liked` to include Spotify's *Liked Songs* / Apple's *Library Songs*
- ISRC-first track matching with artist+title fallback
- Automatic back-off on API rate limits (HTTP 429), so big libraries finish
- Graceful `Ctrl-C` cancellation mid-transfer
- Persists OAuth tokens at `~/Library/Application Support/playlist-cli/config.json`
  (or `$XDG_CONFIG_HOME/playlist-cli/config.json` on Linux), `0600`

## Install

### Homebrew

```
brew install jonaaldas/tap/playlist
```

### Pre-built binaries

Download the archive for your OS/arch from the
[Releases page](https://github.com/jonaaldas/playlist/releases), extract it, and
put `playlist` on your `PATH`.

### go install

```
go install github.com/jonaaldas/playlist@latest
```

### Build from source

```
git clone https://github.com/jonaaldas/playlist
cd playlist
make build       # produces ./playlist with version info baked in
```

Check the version at any time:

```
playlist --version
```

## Setup

### Spotify

1. Create an app at <https://developer.spotify.com/dashboard>.
2. Add redirect URI: `http://127.0.0.1:8123/callback`.
3. Export credentials:
   ```
   export SPOTIFY_CLIENT_ID=...
   export SPOTIFY_CLIENT_SECRET=...
   ```
4. Run `playlist login spotify` — your browser opens, you approve, and the token
   is saved. (Credentials are persisted after the first login, so the env vars
   are only needed once.)

### Apple Music

You need an Apple Developer account with a **MusicKit** key.

1. Go to <https://developer.apple.com/account/resources/authkeys/list>.
2. Create a key, enable MusicKit, download the `.p8` file.
3. Note your **Team ID** and the **Key ID**.
4. Run `playlist login apple`. It will:
   - prompt for Team ID, Key ID, and the path to your `.p8` (prefix with `@`,
     e.g. `@/Users/you/AuthKey_ABCD123456.p8`)
   - mint a developer JWT (ES256, 30-day expiry)
   - open a local MusicKit JS page so you can sign in with your Apple ID and
     grant access to your library
   - capture the `Music-User-Token` and save it

## Usage

### Interactive

```
playlist transfer
```

You'll be prompted to:
1. Pick a direction.
2. Multi-select playlists (★ marks the liked / library songs synthetic
   playlist).
3. Confirm.

### Non-interactive

```
# Copy everything from Spotify to Apple Music, including Liked Songs.
playlist transfer --direction spotify-to-apple --all --liked --yes

# Specific playlists.
playlist transfer --direction apple-to-spotify --playlists p.abc,p.xyz --yes

# List playlists (also shows IDs you can pass to --playlists).
playlist playlists spotify
playlist playlists apple

# Remove every Liked Song by an artist on Spotify (dry-run unless --yes).
playlist remove-artist "Manu Chao"
```

### How matching works

For each source track we look up the destination service in this order:

1. **ISRC** (`isrc:XXXXXXXXXXXX` for Spotify, `filter[isrc]=` for Apple).
2. Free-text **artist + title** search, first result.

Anything not found is collected and printed at the end of the run.

## Notes & limits

- Apple Music's "favorites" concept doesn't perfectly map to Spotify's
  Liked Songs. We use the library *Songs* collection (everything in your
  library) as the analog in the Apple → Spotify direction.
- Apple Music requires `MusicKit JS` for the user token; we serve a tiny local
  page during `login apple` to capture it. No third-party server is involved.
- Rate limits: both providers throttle. The client honors `Retry-After` and
  retries automatically; very large libraries still run sequentially to stay
  well under quota.
- Your tokens and the Apple private key are stored in plaintext in the config
  file (mode `0600`). Treat that file as a secret.

## Development

```
make build       # build with version/commit/date baked in
make test        # go test ./...
make lint        # gofmt check + go vet
make fmt         # gofmt -w .
make snapshot    # local goreleaser build (no publish)
```

CI (`.github/workflows/ci.yml`) runs gofmt, vet, build, and `go test -race` on
every push and pull request.

## Releasing

Releases are cut by [GoReleaser](https://goreleaser.com) on a version tag:

```
git tag v0.1.0
git push origin v0.1.0
```

The release workflow builds macOS/Linux/Windows binaries (amd64 + arm64),
publishes them to GitHub Releases, and updates the Homebrew formula in
`jonaaldas/homebrew-tap`. The tap update requires a `HOMEBREW_TAP_GITHUB_TOKEN`
repository secret (a PAT with `repo` scope on the tap).

Validate the config locally before tagging with `make release-check`.

## License

[MIT](LICENSE) © Jonathan Aldas
