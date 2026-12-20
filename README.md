# Khinetic

A small, local workspace for PM and QA work, with Claude agents.

![Project overview](docs/screenshots/overview.png)

## Download

**[⬇ Download Khinetic for Mac](https://github.com/yethusoe91/Khinetic/releases/latest/download/Khinetic.dmg)** — open the `.dmg` and drag Khinetic to Applications. Older versions are on the [releases page](https://github.com/yethusoe91/Khinetic/releases).

- macOS, Apple Silicon or Intel. Signed and notarized by Apple.
- Needs [Claude Code](https://claude.com/claude-code): install it, then run `claude` once and log in, or add a Claude API key in Settings → General → Claude. By default the key is only used to re-run a message once when your subscription hits its usage limit; you can also choose subscription only or API key always.
- Updates itself in the background.

Prefer the terminal? Install the server with one line; it runs at login and opens http://khinetic.localhost:7790:

```sh
curl -fsSL https://raw.githubusercontent.com/yethusoe91/Khinetic/main/install.sh | sh
```

Uninstall with `khinetic uninstall`. Your data stays in `~/.khinetic`.

## Tour

### Ask the Lead to plan, pick the cards you want

![Lead proposes cards](docs/screenshots/lead-plan.png)

### Chat with Lead, PM, QA, QA + PM and Helper agents

Tables copy straight into Sheets and Jira.

![Chat](docs/screenshots/chat.png)

### Read artifacts without leaving the chat

![Artifacts drawer](docs/screenshots/artifacts.png)

### Board with cards that wait for each other

Each card shows who did what, every agent run and its cost.

![Card](docs/screenshots/card.png)

### Schedule agents to run on their own

![Schedule](docs/screenshots/schedule.png)

### See runs, tokens and spend

![Metrics](docs/screenshots/metrics.png)

### Five themes, light and dark

![Themes](docs/screenshots/themes.png)

Also: memory, templates, skills, notifications, keyboard shortcuts and daily backups. See [all features](docs/features.md).

Everything stays on your Mac, in `~/.khinetic`.

## Develop

Build, test and release: [docs/development.md](docs/development.md).

```sh
go build -o khinetic . && ./khinetic -open
```
