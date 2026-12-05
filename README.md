# Heed

**A self-hosted academic assistant for Universitas Brawijaya students, delivered through Discord.**

[![CI](https://github.com/faiqunnabil/heed/actions/workflows/ci.yml/badge.svg?branch=dev)](https://github.com/faiqunnabil/heed/actions/workflows/ci.yml)
![Go 1.26](https://img.shields.io/badge/Go-1.26-00add8?logo=go&logoColor=white)
![Platforms](https://img.shields.io/badge/platforms-linux%20%7C%20windows%20%7C%20macOS-2ea44f)
![Docker](https://img.shields.io/badge/docker-distroless%20nonroot-2496ed?logo=docker&logoColor=white)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

Heed pulls assignments and deadlines from Brone, the Moodle-based e-learning platform at
Universitas Brawijaya, and pushes timely reminders to a private Discord channel. Each person runs
their own instance with their own bot, database, and encryption key, so no credentials are ever
shared with a third party. Brone access uses the Moodle calendar export URL, never a password.

Class schedules, attendance reminders, and Google Calendar support are planned.

> Independent project, not affiliated with Universitas Brawijaya.

## Contents

- [Features](#features)
- [How it works](#how-it-works)
- [Getting started](#getting-started)
- [Commands](#commands)
- [Configuration](#configuration)
- [Security](#security)
- [Troubleshooting](#troubleshooting)
- [Project structure](#project-structure)
- [Technical overview](#technical-overview)
- [Development](#development)
- [License](#license)

## Features

- **Brone sync.** Assignments and deadlines are read from the Moodle calendar export every 20
  minutes by default. An empty or invalid feed is never treated as "every assignment was deleted".
- **Tiered reminders.** Reminders fire 3 days, 1 day, and 3 hours before a deadline by default.
  When several offsets elapse at once, only the most urgent one is sent.
- **Actionable cards.** Each reminder is a color-coded card with the course, a live countdown,
  the exact deadline in your own time zone, a link to Brone, and buttons to mark it done, snooze it
  for 1 or 3 hours, or dismiss it.
- **Quiet hours.** Reminders are deferred between 23:00 and 06:00 by default, unless the deadline
  is less than 2 hours away. Deferred reminders are never dropped.
- **Morning brief.** At 06:30 by default, one message lists what is due today and in the next three
  days, plus overdue assignments. Empty briefs are skipped unless enabled, and the brief waits for
  quiet hours to end.
- **Submission tracking.** With `/connect submissions`, Heed reads your submission status from
  Brone and stops reminding you about tasks you have already submitted.
- **Change notices.** New assignments and moved deadlines are posted as a silent message, and
  reminders are re-armed against the new date. The initial import is never announced.
- **Settings from Discord.** Reminder offsets, quiet hours, the brief, and owner mentions can be
  changed with `/settings` and take effect without a restart. Stored values override the
  environment defaults.
- **Sync monitoring.** Every sync is recorded. After three consecutive failures (configurable),
  the owner gets one alert with a concrete fix, such as regenerating the calendar URL, and a short
  notice once syncing recovers.
- **Encrypted secrets.** Credentials are stored with AES-256-GCM. The key lives only in the
  environment and never in the database.
- **Single-owner access.** The bot serves one channel and, optionally, one Discord user. Everyone
  else is rejected without seeing any data.

## How it works

```
Brone (iCal)  ──►  sync every ~20 minutes  ──►  SQLite
                                                   │
                  reminders evaluated every minute ◄┘
                                │
                     Discord (your private channel)
```

The reminder engine is a pure function of its inputs. Delivery follows record, send, and roll back
on failure, so a Discord outage never loses a reminder and a restart never duplicates one.

## Getting started

Setup takes about five minutes and needs only one value: your bot token.

### Requirements

- Docker with Compose, or Go 1.26 or later to build from source
- A Discord account and a server where you can add bots
- A Brone account

### 1. Create a Discord bot

1. Open the [Discord Developer Portal](https://discord.com/developers/applications), select
   **New Application**, and give it a name.
2. Under **Bot**, select **Reset Token** and copy the token. Turn off **Public Bot** so only you can
   invite it. No privileged gateway intents are required.

### 2. Start Heed

```bash
cp .env.example .env    # paste the token into HEED_DISCORD_TOKEN
docker compose up -d
docker compose logs heed
```

The logs show an invite link and a one-time setup code:

```
  Heed is running but not set up yet.

  1. Invite the bot to your server:
     https://discord.com/oauth2/authorize?client_id=...
  2. Create a private channel and add the bot to it.
  3. In that channel, run:  /setup code:ABCD-EFGH
```

An encryption key is generated on first start and kept in its own volume (`heed-keys`). Back it up
separately from the database volume.

### 3. Set up in Discord

1. Open the invite link and add the bot to your server.
2. Create a **private channel** and add the bot to it.
3. In that channel, run `/setup code:ABCD-EFGH` with the code from the logs. The channel and your
   account are saved; only you can use Heed's commands.
4. Run `/connect brone` and paste your Brone calendar URL into the form. In Brone, open
   **Calendar → Export calendar**, choose **All events** and **Recent and next 60 days**, then copy
   the URL from **Get calendar URL**. Heed checks the feed, stores the URL encrypted, and runs the
   first sync. The URL is never posted in the channel.

5. Optionally, run `/connect submissions` so Heed stops reminding you about tasks you have already
   submitted. Enter your UB username and password once; Heed exchanges them for a Brone mobile key
   and does not store the password. If your account signs in through UB SSO only, sign in to Brone
   in your browser, open
   `view-source:https://brone.ub.ac.id/admin/tool/mobile/launch.php?service=moodle_mobile_app&passport=heed&urlscheme=moodlemobile&confirmed=1`,
   find the line containing `token=`, and paste it into the key field instead.

On first sync, every assignment already inside a reminder window receives a single message for its
most urgent offset, so several messages may arrive at once.

To serve two people, run two instances with separate bots, `.env` files, and volumes. To move Heed
to another channel later, run `/setup` there.

### Without Docker

```bash
make build
make run
```

The key file defaults to `keys/heed.key` next to the `data` directory. The calendar URL can also
be stored from the command line with `heed secret set brone_ical_url`, which reads it from stdin.

## Commands

### Discord

| Command | Description |
|---|---|
| `/tasks [range]` | Upcoming tasks for the next 7 days (default), 30 days, or all |
| `/brief` | Today's tasks and the next three days, on demand |
| `/sync` | Sync from Brone now |
| `/status` | Open tasks, uptime, last sync, last success, and failure streak |
| `/settings view\|reminders\|quiet-hours\|brief\|mentions\|reset` | View or change settings |
| `/setup [code]` | Make the current channel Heed's home; the code is needed on first run only |
| `/connect brone` | Link your Brone calendar through a private form |
| `/connect submissions` | Skip reminders for submitted tasks (signs in once to get a Brone mobile key) |
| `/help` | Command list and data sources |
| `/ping` | Liveness check |

All replies are visible only to you. Times use Discord's native timestamps, so they appear in your
own time zone and update live ("in 2 days").

### CLI

| Command | Description |
|---|---|
| `heed serve` | Run the bot and scheduler |
| `heed sync [--check]` | Run one sync, or validate the feed without saving |
| `heed secret set\|list\|delete <name>` | Manage encrypted secrets; values are read from stdin |
| `heed keygen` | Generate a new encryption key |
| `heed version` | Print the version |

## Configuration

All configuration is read from environment variables and validated at startup; every problem is
reported in a single message. See [.env.example](.env.example) for the annotated list. Values
changed with `/settings` are stored in the database and take precedence; `/settings reset`
restores the environment defaults.

| Variable | Required | Default |
|---|---|---|
| `HEED_DISCORD_TOKEN` | Yes | — |
| `HEED_TIMEZONE` | No | `Asia/Jakarta` |
| `HEED_REMINDER_OFFSETS` | No | `3d,1d,3h` |
| `HEED_QUIET_HOURS` | No | `23:00-06:00` |
| `HEED_QUIET_URGENT_WITHIN` | No | `2h` |
| `HEED_SYNC_INTERVAL` | No | `20m` (minimum `5m`) |
| `HEED_FAILURE_NOTIFY_AFTER` | No | `3` |
| `HEED_BRIEF_TIME` | No | `06:30` (`off` to disable) |
| `HEED_REMINDER_INTERVAL` | No | `1m` |
| `HEED_LOG_LEVEL` | No | `info` |
| `HEED_LOG_FORMAT` | No | `text` |
| `HEED_DATA_DIR` | No | `./data` (`/data` in Docker) |
| `HEED_KEY_FILE` | No | `keys/heed.key` (`/keys/heed.key` in Docker), generated on first start |
| `HEED_ENCRYPTION_KEY` | No | Overrides the key file |
| `HEED_DISCORD_CHANNEL_ID`, `HEED_DISCORD_OWNER_ID` | No | Pin the channel and owner instead of `/setup`; set both or neither |
| `HEED_DISCORD_GUILD_ID` | No | Register commands in this server only |
| `HEED_BRONE_BASE_URL` | No | `https://brone.ub.ac.id`, used for submission tracking |

## Security

- No UB password is used. The Brone calendar URL is the only credential; it is encrypted at rest
  and stripped from every log line and error message.
- The calendar URL is entered through a private Discord form (`/connect brone`) or the CLI. It is
  never posted as a message.
- For submission tracking, the UB password is used once to request a Brone mobile key and is never
  stored or logged. Only the key is kept, encrypted, and Heed only calls read functions with it. The
  key carries the same access as the Moodle app, so treat it like a password.
- The bot serves a single channel and a single owner. Claiming it requires a one-time code that is
  only shown in the server logs.
- The container runs as a non-root user on a distroless image with a read-only filesystem and all
  capabilities dropped.
- Never commit `.env`, `data/`, or `keys/`.
- Back up the encryption key (the `heed-keys` volume or `HEED_ENCRYPTION_KEY`) separately from the
  database. Losing it means the calendar URL must be connected again.

## Troubleshooting

| Symptom | Likely cause |
|---|---|
| `/status` reports a Brone failure | The calendar URL is wrong or its token was regenerated. Get a new URL and run `/connect brone` again. |
| `did not return a calendar` | The URL points to a login page instead of the calendar file. |
| Slash commands do not appear | Check that the bot was invited with the link from the logs, then restart the Discord app. |
| The setup code is rejected | Codes change on every restart. Use the one from the latest `docker compose logs heed`. |
| The bot replies that it only serves its owner | The command was run from another channel or account. Run `/setup` in the right channel to move Heed. |
| Reminders do not arrive | Check quiet hours and the time zone, then run `/status`. |

## Project structure

```
heed/
├── cmd/heed/                 Composition root and CLI
├── internal/
│   ├── domain/               Business types: Item, Status, Source
│   ├── reminder/             Pure reminder engine
│   ├── ports/                Interfaces to the outside world
│   ├── app/                  Use cases: Syncer, Reminders, Tasks, Health
│   ├── present/              Message and card formatting
│   ├── config/               Environment parsing and validation
│   ├── secrets/              AES-256-GCM encryption and vault
│   ├── ical/                 iCalendar parser
│   ├── scheduler/            Periodic jobs with recovery
│   ├── clock/                Real and fake clocks
│   ├── source/brone/         Brone calendar source
│   ├── store/sqlite/         SQLite store with embedded migrations
│   ├── store/memory/         In-memory store for tests
│   └── adapters/discord/     Slash commands, buttons, notifications
├── Dockerfile                Multi-stage build to a distroless image
├── docker-compose.yml        Single-instance deployment
├── Makefile                  Build, test, and check targets
└── LICENSE                   MIT License
```

## Technical overview

| Area | Approach |
|---|---|
| Architecture | Hexagonal (ports and adapters). The core depends only on the standard library and interfaces in `ports` |
| Dependencies | Two third-party libraries, both in adapters: `discordgo` and the pure-Go `modernc.org/sqlite` driver |
| Storage | SQLite in WAL mode with a single connection, forward-only migrations embedded in the binary, timestamps as Unix seconds UTC |
| Reminders | Deterministic engine driven by an injected clock, with at-least-once delivery and database-level deduplication |
| Sync | Pure `planSync` diff applied in one transaction, with tolerance for empty or broken feeds |
| Secrets | AES-256-GCM with the secret name as additional authenticated data |
| Networking | HTTPS only, 5 MiB response limit, bounded redirects and timeouts, tokens stripped from errors |
| Packaging | Static binary with CGO disabled and an embedded time zone database, shipped on `distroless/static` as a non-root user |

## Development

Install the pinned tools and git hooks once:

```bash
make tools
make hooks
```

| Tool | Purpose |
|---|---|
| [golangci-lint](https://golangci-lint.run) | Linting and formatting (`gofmt`, `goimports`), configured in `.golangci.yml` |
| [govulncheck](https://go.dev/doc/security/vuln/) | Reachability-based scanning against the Go vulnerability database |
| [lefthook](https://lefthook.dev) | Git hooks: format and lint on commit, Conventional Commits check, tests on push |

Common targets:

```bash
make check         # golangci-lint and race-enabled unit tests
make integration   # SQLite integration tests against the real driver
make vuln          # govulncheck
make fmt           # format the code
make build         # build ./bin/heed
make help          # list all targets
```

The race detector requires CGO; on machines without a C toolchain, run `make test` instead. CI
runs a module tidiness check, golangci-lint, race-enabled unit and integration tests, govulncheck,
and a Docker build with a smoke test on every pull request, plus a weekly vulnerability scan.
Dependabot keeps Go modules, GitHub Actions, and the Docker base images up to date.

Contributions follow a branch-per-change workflow: topic branches (`feat/`, `fix/`, `docs/`,
`refactor/`, `chore/`, `ci/`, `build/`) open pull requests into `dev`, and commits use single-line
[Conventional Commits](https://www.conventionalcommits.org/).

## License

Released under the [MIT License](LICENSE). Brone, SIAM, and Universitas Brawijaya names belong to
their respective owners.
