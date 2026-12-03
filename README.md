# Khinetic

A small, local workspace for PM and QA work, with Claude agents.

- **Floor**: every project as a room, with agents at their desks. Working agents bounce and show what they're doing.
- **Summary**: one day at a glance: what agents worked on, what failed, cards finished and created, and cards waiting for your review. Step back through earlier days.
- **Metrics**: the last 7, 30 or 90 days for all projects or one: runs, success rate, cards done, cycle time, spend per week and tokens, with daily charts and a breakdown by agent and by project.
- **Projects**, each with:
  - **Chat**: a list of chat sessions with five agents: Lead, PM, QA, QA + PM and Helper, grouped by day and searchable by message text. Chats resume where they left off. Type `#` to link a card: the agent gets that card's details, and `#12` in any message opens the card. Retry a failed turn, or press ↑ to edit and resend your last message.
  - **QA + PM agent**: for people who do both jobs. It writes test cases, bug reports, user stories and status updates, and answers in tables and lists that paste cleanly into Sheets and Jira. Set **New chats start with** in the project settings to this agent (or any other) and **New** in the chat list starts that chat in one click; leave it on "Pick an agent each time" to choose.
  - **Pinned chats**: pin a chat from its `...` menu to keep it in a **Pinned** group at the top of the chat list.
  - **Chat-only layout**: in the palette menu choose **Layout: Chat only** to hide Floor, Summary, Metrics, Skills and the Board tab. Home opens your last chat. Choose **Layout: Everything** to get them back.
  - **Copy for Sheets / Copy for Jira**: under every agent reply, **Copy for Jira** converts the whole reply to Jira wiki markup (headings, bold, lists, code, links, tables). When the reply has a markdown table, **Copy for Sheets** copies it as tab-separated text that pastes as cells in Google Sheets or Excel; several tables are separated by a blank row.
  - **Artifacts drawer**: the chat header has an Artifacts button that opens a side panel with the project's artifacts. Click one to read it without leaving the chat; use **Open full page** for the full view.
  - **Board**: To do, Doing, QA and Done columns. Drag cards between columns, or press Enter on a focused card to open it. Each card has a Run button that starts an agent on it in the background (up to 6 at once). A card can wait for other cards: pick the agent to start it, and it starts by itself once they are all Done. The Lead can plan a whole chain in one proposal. Opening a card shows its details and an activity timeline: who created, moved or edited it, every agent run with its cost, approvals and send-back notes. Agents see the same history through MCP.
  - **Memory**: facts agents read at the start of every chat, and again when one is added mid-chat. Mark one Global to share it with every project.
  - **Settings**: folder (Browse opens the macOS folder window), model, permission mode, an optional Claude in Chrome switch, and "Use my Claude Code setup". New projects run lean: only Khinetic's tools, your project's skills and Claude in Chrome, without your own MCP servers, plugins, hooks or user settings. That saves about a third of the input tokens per turn and keeps your other tools out of the project. Turn the switch on to load your full setup; projects made before this switch existed keep it on.
- **Notifications**: when an agent finishes a card or replies in a chat you aren't looking at, a toast links to it and the chat and project get an unseen mark. With the tab in the background you get a browser notification (allow it from the sidebar); with no Khinetic tab open, a macOS notification.
- **Templates**: reusable cards and chat prompts, for all projects or one. Write `{{field}}` where a value changes and fill it in when you use the template: from **Start from** in New card, or the templates button next to the message box. Starters: Regression test plan, Bug report, Release checklist, Test this page, Write release notes, Status update.
- **Themes**: Rose, Dusk, Sage and Mist, each in light and dark or following the system, from the palette button at the bottom of the sidebar. The same menu shows your version with a Check for updates button, and turns break reminders on or off: a notification to drink water every 30 minutes and take a restroom break every 2 hours (a toast if notifications are not allowed).
- **Skills**: shared by every agent, stored as a Claude Code plugin in `<data>/plugin/skills` and loaded with `--plugin-dir`. Starter skills: write-test-cases, bug-report, user-story, status-update.

Everything stays on this Mac. Data lives in `~/.khinetic/khinetic.db` (SQLite) unless you pass `-data`.

## Requirements

- macOS (Apple Silicon or Intel) with [Claude Code](https://claude.com/claude-code) installed. Run `claude` once and log in.

## Install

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

`UNIVERSAL=1 npm run server` builds the bundled server for both Apple Silicon and Intel. Builds are not notarized yet, so the first open needs right-click → Open.

When the desktop app is in `/Applications`, `khinetic install` skips its own browser shortcut app.

### Updates

The app checks GitHub releases 90 seconds after launch and then every 6 hours. It downloads and installs a new version in the background, then shows a notification. **Khinetic → Restart to Update** applies it right away, waiting for running agents to finish first. Otherwise the new version starts the next time you open the app. **Khinetic → Check for Updates…** checks on demand.

Updates are signed with the key in `~/.tauri/khinetic-updater.key`. `npm run build` and `npm run dmg` sign with it when it exists, and take the app version from the latest git tag. The release workflow needs the key and its password as the repository secrets `TAURI_SIGNING_PRIVATE_KEY` and `TAURI_SIGNING_PRIVATE_KEY_PASSWORD`. It publishes `Khinetic.app.tar.gz`, the `.dmg` and `latest.json` next to the server archives.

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

Push a tag such as `v0.1.0`. The release workflow tests, builds `khinetic-darwin-arm64` and `khinetic-darwin-amd64`, and publishes them with `checksums.txt`. The install script needs the repository (or its releases) to be public.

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
