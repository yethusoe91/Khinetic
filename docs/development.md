# Development

## Install script

```sh
curl -fsSL https://raw.githubusercontent.com/yethusoe91/Khinetic/main/install.sh | sh
```

This downloads the latest release for your Mac to `~/.local/bin/khinetic`, checks its SHA-256, and runs `khinetic install`, which:

- starts Khinetic now and at every login (a LaunchAgent at `~/Library/LaunchAgents/dev.khinetic.plist`, restarted if it crashes),
- adds **Khinetic.app** to `~/Applications`, so you can open it from Launchpad, Spotlight or the Dock,
- opens **http://khinetic.localhost:7790**.

`*.localhost` always points at your own Mac, so the name needs no `sudo`, no `/etc/hosts` entry and no extra software. Pass flags through to choose a port or data folder:

```sh
curl -fsSL https://raw.githubusercontent.com/yethusoe91/Khinetic/main/install.sh | sh -s -- -addr 127.0.0.1:7799
```

Set `KHINETIC_VERSION=v0.1.0` to install a specific release, or `KHINETIC_BIN_DIR` to install somewhere else.

Khinetic checks GitHub for a new release every few hours and shows a notice in the sidebar; press **Update** there, or run `khinetic update`. It downloads the latest release, checks its SHA-256, replaces the binary and restarts Khinetic with the same port and data folder. It waits while agents are working; add `-force` to update anyway. If the new version doesn't start, the old one is put back and restarted, and the sidebar says so. To check right away, open the palette menu at the bottom of the sidebar and press **Check for updates**.

Uninstall with `khinetic uninstall`. It stops Khinetic and removes the LaunchAgent and Khinetic.app; your data stays in `~/.khinetic`. Delete that folder too to remove everything.

## Desktop app

`desktop/` (macOS only) wraps the same UI in a native macOS window (Tauri 2) with the Khinetic server bundled inside, so it installs like any other app.

- If a Khinetic server already runs for the data folder (for example the LaunchAgent from `khinetic install`), the app opens it. Otherwise it starts the bundled server on a free port and stops it when you quit.
- Closing the window keeps Khinetic running in the menu bar; quit from the menu bar icon or with Cmd+Q.
- Cmd+, opens Settings. Links to other sites open in your browser, downloads go to `~/Downloads`, and agent notifications show as macOS notifications.
- `KHINETIC_DATA=/some/folder` points the app at another data folder (default `~/.khinetic`). The server writes its log to `desktop.log` there.

Build it (needs Go, Rust and Node):

```sh
cd desktop
npm install
npm run build   # Khinetic.app in src-tauri/target/release/bundle/macos
npm run dmg     # the app plus a .dmg
```

`UNIVERSAL=1 npm run server` builds the bundled server for both Apple Silicon and Intel.

Release builds are signed with a Developer ID and notarized by Apple, so the downloaded `.dmg` and app open without a Gatekeeper warning. Local builds are ad-hoc signed unless you set `APPLE_SIGNING_IDENTITY="Developer ID Application"`, so the first open of one needs right-click → Open.

When the desktop app is in `/Applications`, `khinetic install` skips its own browser shortcut app.

### Updates

The app checks GitHub releases 90 seconds after launch and then every 6 hours. It downloads and installs a new version in the background, then shows a notification. **Khinetic → Restart to Update** applies it right away, waiting for running agents to finish first. Otherwise the new version starts the next time you open the app. **Khinetic → Check for Updates…** checks on demand.

Before a new version opens your data, Khinetic saves a copy of it (**Before an update** in Settings → General → Backups) and keeps the last 3. Database changes are applied all together or not at all. The app waits if the server doesn't say whether agents are working, for up to about 5 minutes, and checks again after the restart countdown.

Before installing an update, the app keeps a copy of itself in `~/.khinetic/app-update`. If the new version's server stops or doesn't answer within 2 minutes, the app puts that copy back, reopens and says so. It doesn't install the failed version again unless you choose **Check for Updates…** and confirm. Your data is never rolled back by itself: if the older version can't open it either, Khinetic offers the copy made before the update. This can't help if the new app crashes before its window opens; reinstall from the `.dmg` then. The version you update *from* does the saving, so it needs to have this feature.

A build that isn't exactly a release tag is a local build: it doesn't look for updates by itself, and **Check for Updates…** asks before a release replaces it.

Updates are signed with the key in `~/.tauri/khinetic-updater.key`. `npm run build` and `npm run dmg` sign with it when it exists, and take the app version from the latest git tag. The release workflow needs the key and its password as the repository secrets `TAURI_SIGNING_PRIVATE_KEY` and `TAURI_SIGNING_PRIVATE_KEY_PASSWORD`. It publishes `Khinetic.app.tar.gz`, the versioned `.dmg`, a copy named `Khinetic.dmg` (so `releases/latest/download/Khinetic.dmg` always gets the newest) and `latest.json` next to the server archives.

To sign and notarize, the release workflow also needs these repository secrets; without them it warns and builds an ad-hoc signed app:

| Secret | Value |
|---|---|
| `APPLE_CERTIFICATE` | the Developer ID Application certificate and key as a base64 `.p12` |
| `APPLE_CERTIFICATE_PASSWORD` | the `.p12` password |
| `APPLE_API_KEY` | the contents of an App Store Connect API key (`.p8`, Developer role) |
| `APPLE_API_KEY_ID` | that key's ID |
| `APPLE_API_ISSUER` | the team's issuer ID |

The workflow signs the app and the bundled server with the hardened runtime, notarizes and staples the app and the `.dmg`, and fails if any of those checks don't pass.

## Run from source

Needs Go 1.25+.

```sh
go build -o khinetic .
./khinetic -open
```

This serves http://khinetic.localhost:7790. Ctrl+C (or SIGTERM) shuts down cleanly: running agents and the processes they started are stopped first. `./khinetic install` sets up the LaunchAgent for this build.

Flags:

| flag | default | |
|---|---|---|
| `-addr` | `127.0.0.1:7790` | listen address |
| `-host` | `khinetic.localhost` | name the browser opens; `localhost` or any name ending in `.localhost` |
| `-data` | `~/.khinetic` | database, skills plugin, attachments and agent workspaces |
| `-open` | off | open the browser on start |

## Release

List changes under `## Next` in `CHANGELOG.md` as you make them. To release, rename that heading to the version (`## v0.1.0`), commit, and push a tag with the same name. Check the notes first with `sh scripts/release-notes.sh v0.1.0`; the workflow stops at once if they are missing.

The release workflow tests, builds `khinetic-darwin-arm64` and `khinetic-darwin-amd64`, then builds, signs and notarizes the desktop app (see [Updates](#updates)). It publishes everything in one last step, so if any part fails the previous release stays the latest. The install script needs the repository (or its releases) to be public.

## Test

```sh
go vet ./... && go test ./...
```

The markdown XSS checks in `testdata/md_test.mjs` run when `node` is installed and are skipped otherwise.

End-to-end use cases (needs Google Chrome and `node`):

```sh
./e2e/run.sh
```

It builds Khinetic, starts it on a free port with a throwaway data folder, and drives the UI in headless Chrome through 17 PM/QA use cases: plan with the Lead, run a card, review and send back, memory, artifacts, attachments, search, usage with Summary and Metrics, asking and steering a working agent, stop, chained cards, templates, delete. `e2e/bin/claude` stands in for Claude Code: it calls Khinetic's MCP tools the way an agent would, so no tokens are spent and your own data is never touched. Screenshots are saved and their folder is printed at the end; set `E2E_OUT` to keep them somewhere else.

## How agents work

Each message runs `claude -p` in the project's folder (or in a private workspace under `<data>/workspaces`), with:

- a persona prompt (Lead / PM / QA / QA + PM / Helper) and the project's memories,
- a `khinetic` MCP server at `/mcp/<project>` with the tools `board_list`, `board_add`, `board_update`, `board_move`, `remember`, `recall`, `forget`, `task_run` and `task_status`,
- `--resume`, so each chat session continues the same Claude conversation,
- the project's permission mode (default `acceptEdits`).

The server only answers requests addressed to `localhost`, `*.localhost` or a loopback IP (so a web page can't reach it through DNS rebinding), only accepts same-origin requests, caps request bodies at 1 MiB (10 MB for attachments), and serves the UI with a strict Content-Security-Policy.
