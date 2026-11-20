# Heed — Product Requirements Document (PRD)

| | |
|---|---|
| **Product** | Heed — a personal, self-hosted academic assistant for university students, running on Discord |
| **Document version** | 0.1 (draft as the basis for implementation) |
| **Date** | 20 November 2026 |
| **Product owner** | Project initiator (Universitas Brawijaya student) |
| **Name status** | Decided: **Heed** (formerly `ubot`, dropped due to a conflict with UBot Studio) |
| **License status** | Undecided (see [D-1](#17-open-decisions)); initial recommendation MIT |
| **Code baseline** | Milestones M1 and M2 already exist (Go module named `ubot`, must be renamed; see [MIG-1](#7-functional-requirements)) |
| **Interface language** | Indonesian (ready for internationalization) |

> **How to read this document.** Sections 1–5 explain *why* and *for whom*. Sections 6–9 explain
> *what* must be built, with requirement IDs (`FR-…`, `NFR-…`) that can be referenced from issues,
> PRs, and tests. Sections 10–14 outline *how*. Sections 15–18 cover the roadmap, risks, and open
> decisions. The keywords **MUST**, **SHOULD**, and **MAY** are used as defined in RFC 2119.

---

## Table of Contents

1. [Executive summary](#1-executive-summary)
2. [Background and problem](#2-background-and-problem)
3. [Goals, non-goals, and success metrics](#3-goals-non-goals-and-success-metrics)
4. [Users and scenarios](#4-users-and-scenarios)
5. [Product principles](#5-product-principles)
6. [Scope and baseline status](#6-scope-and-baseline-status)
7. [Functional requirements](#7-functional-requirements)
8. [Key behavior specifications](#8-key-behavior-specifications)
9. [Non-functional requirements](#9-non-functional-requirements)
10. [Architecture](#10-architecture)
11. [Data model](#11-data-model)
12. [Configuration, secrets, and deployment](#12-configuration-secrets-and-deployment)
13. [Security and privacy](#13-security-and-privacy)
14. [Testing and quality strategy](#14-testing-and-quality-strategy)
15. [Roadmap and exit criteria](#15-roadmap-and-exit-criteria)
16. [Risks and mitigations](#16-risks-and-mitigations)
17. [Open decisions](#17-open-decisions)
18. [Legal and ethical considerations](#18-legal-and-ethical-considerations)
19. [Appendices](#19-appendices)

---

## 1. Executive summary

Heed is a *self-hosted* Discord bot that acts as a personal academic assistant for a single
student. It pulls assignments and deadlines from Brone (UB's Moodle-based e-learning platform),
sends reminders at the right time, assists with SIAM attendance without opening the campus site,
and manages Google Calendar (including invitations and RSVPs). Later it can connect to Gmail and
answer questions through the `/ask` command.

Three design decisions shape the entire product:

1. **One instance per person.** Each user runs their own Heed with their own Discord bot, channel,
   database, and encryption key. There is no multi-tenancy, no central service, and no complex
   "who is this user" checks. The repository owner runs two instances (for themselves and their
   partner); other UB students are free to run their own.
2. **Go core, hexagonal architecture.** Business logic is pure and tested; Discord, SQLite, Brone,
   and Google are only adapters. Low-code tools (n8n) may run alongside via API/webhook, never as
   the foundation.
3. **Secure by default and honest about limits.** Heed does not ask for a UB password when another
   path exists, encrypts every secret, and never performs attendance autonomously or fraudulently.

---

## 2. Background and problem

### 2.1 Problem

UB students must monitor many separate systems:

- **Brone** (Moodle) holds assignments, quizzes, and forums. Deadlines are scattered per course and
  do not always produce reliable notifications.
- **SIAM** holds schedules, course registration (KRS), grades, and, depending on campus
  mechanisms, attendance-related functions.
- **Google Calendar and Gmail** hold personal agendas, meeting and organization invitations, and
  campus email.

The result: forgotten assignments, late attendance, and personal schedules disconnected from the
academic workload. Students already live in chat apps; a single place that *pushes* information to
them, rather than one they must *check*, is more effective.

### 2.2 Why existing solutions fall short

- Generic Discord reminder bots (widely available) do not read Brone and have no academic context.
- Existing Moodle notification projects generally target other platforms, rely on passwords or
  tokens without sound secret handling, and do not know UB conventions (WIB time zone, SIAM, Brone).
- Centralized hosted services require students to hand campus credentials to a third party. That
  risk is unnecessary; self-hosting removes it.

### 2.3 Opportunity

UB uses Moodle, and Moodle offers a token-based iCal calendar export that covers assignments and
deadlines without ever touching a password. This allows the core value of the product (deadline
reminders) to be delivered with very low security risk.

---

## 3. Goals, non-goals, and success metrics

### 3.1 Goals

| ID | Goal |
|---|---|
| G1 | No Brone assignment is missed through forgetfulness: every active assignment receives a timely reminder. |
| G2 | Students do not need to open Brone, SIAM, or Calendar for daily tasks; Discord is enough. |
| G3 | Installable within minutes by non-experts using Docker, without editing code. |
| G4 | Secure: credentials and tokens never leak through logs, errors, or Discord; all are encrypted at rest. |
| G5 | Extensible: adding a data source or feature does not change the core; `/ask` and the agent can grow in the same repository. |
| G6 | Adoptable by other UB students without the repository owner managing their data. |

### 3.2 Non-goals (explicit)

- **Not a multi-user service or SaaS.** No accounts, web login, or shared database.
- **Not a tool for gaming campus systems.** No autonomous attendance, location spoofing, automated
  captcha solving, or completing or submitting assignments on the user's behalf.
- **Not a replacement for Brone or SIAM.** Heed reads and reminds; academically meaningful actions
  remain the user's decision.
- **Not a general chat client.** The focus is academic work and productivity; general
  conversational capability is available only through `/ask` (M9).
- **Not a standalone mobile or web app.** The only interface is Discord (plus an optional API).
- **Does not manage UB accounts** (password resets and the like).

### 3.3 Success metrics

| Metric | Target | Measurement |
|---|---|---|
| Active assignments that never receive a reminder before the deadline | **0** for assignments synced before the last offset | Automated tests + `reminder_sent` log |
| Duplicate reminders for the same (assignment, offset) | **0** | DB constraint + tests |
| Latency for a new assignment to appear in Heed | ≤ 1 sync interval (default 20 minutes) | Tests + `sync_runs` log |
| Time from `git clone` to first reminder (new user following the docs) | ≤ 30 minutes | Trial with 3 non-developer students |
| Slash command response (ack) | < 3 seconds, p95 < 1 second for local commands | Interaction duration logs |
| Idle memory | < 100 MiB; image size < 50 MiB | CI check |
| Sync failures reported to the owner | 100% after N consecutive failures (default 3) | Tests |
| Secret leaks in logs or errors during tests | **0** | "No secret in output" tests |

---

## 4. Users and scenarios

### 4.1 Personas

**P1 — Rani, fifth-semester student (end user, moderately non-technical).**
Takes many courses and often forgets small deadlines (quizzes, forums). Can run
`docker compose up` with a step-by-step guide. Wants Discord notifications that stay quiet at night.

**P2 — Dimas, repository owner (developer).**
Runs two instances (for himself and his partner) on one server. Wants a professional architecture
that is easy to test and can be extended to Calendar, Gmail, and an agent.

**P3 — Sinta, study group organizer.**
Uses Google Calendar for group schedules, invites friends, and needs to see RSVPs.
Does not use other features.

### 4.2 Primary user stories

| ID | As a … | I want … | So that … | Release |
|---|---|---|---|---|
| US-01 | Student | to receive Brone assignment reminders 3 days, 1 day, and 3 hours before the deadline | I am not late submitting | M2 ✅ |
| US-02 | Student | to mark an assignment done, snooze a reminder, or dismiss it with buttons | reminders stop bothering me once handled | M2 ✅ |
| US-03 | Student | to see upcoming assignments with `/tugas` | I know this week's workload | M2 ✅ |
| US-04 | Student | not to be disturbed between 23:00 and 06:00 unless a deadline is very close | I sleep well yet stay safe | M2 ✅ |
| US-05 | Student | to receive a morning brief with today's assignments and schedule | I can plan my day | M3 |
| US-06 | Student | to change offsets and quiet hours through a command | I do not need to edit configuration files | M3 |
| US-07 | Student | to add, edit, and delete Google Calendar events from Discord | I do not switch apps | M4–M5 |
| US-08 | Student | to choose the target calendar (personal, shared) using aliases | events land in the right place | M5 |
| US-09 | Student | to invite people to events and see RSVPs | I can coordinate without opening Calendar | M6 |
| US-10 | Student | to be notified when attendance opens and confirm with one button | I do not open the campus site | M7 (conditional) |
| US-11 | Student | to record personal tasks outside Brone with the same reminders | I have one place for every deadline | Post-M3 |
| US-12 | Student | to be warned when sync fails repeatedly | I do not mistake a broken bot for "no assignments" | M3 |
| US-13 | Student | to ask free-form questions (`/ask jadwalku besok?`) | I get quick answers without memorizing commands | M9 |
| US-14 | Developer | to set up a new instance with one `.env` and one command | setup is fast and repeatable | M1 ✅ |

### 4.3 Failure scenarios that must be handled well

- Brone is unreachable, the token has expired, or it mistakenly returns an empty feed.
- A lecturer changes or deletes a deadline after a reminder was sent.
- The bot stops or restarts in the middle of sending a reminder.
- The user snoozes a reminder past the deadline.
- Discord rate-limits the bot or an interaction expires.

---

## 5. Product principles

1. **Push, don't pull.** Important information comes to the user; the user does not need to check.
2. **Silence is a feature.** One most-relevant reminder per evaluation; quiet hours; no spam.
3. **Minimal, encrypted, invisible secrets.** Prefer scoped tokens over passwords. Never in logs, errors, or messages.
4. **Human in the loop for meaningful actions.** Actions that change external data or carry academic weight require explicit confirmation.
5. **Honest when uncertain.** An empty feed is not "every assignment was deleted"; a failed source is not "no assignments".
6. **Pure core, messy edges.** Time and reminder logic is pure and deterministic; I/O lives only in adapters.
7. **One instance, one owner.** Reject multi-tenant complexity from the start.
8. **Easy for non-experts to install.** Configuration through the environment, a single image, step-by-step documentation.

---

## 6. Scope and baseline status

### 6.1 In scope (version 1.0)

Brone assignment reminders, task commands, morning brief, settings, Google Calendar (CRUD, multiple
calendars, invitations and RSVPs), SIAM attendance (conditional on research results), hardening, and
release. Post-1.0: `/ask`, webhook/MCP API, Gmail, and the additional features in
[§7.12](#712-additional-feature-backlog).

### 6.2 Out of scope

See [§3.2](#32-non-goals-explicit). Additionally, support for chat platforms other than Discord
(Telegram, WhatsApp) is not planned; the architecture allows it through the `Notifier` port, but it
will not be built.

### 6.3 Baseline status (M1 + M2 work)

| Area | Status | Notes |
|---|---|---|
| Domain (`Item`, `Status`), clock | ✅ Done, tested | |
| Pure reminder engine (offsets, quiet hours, snooze, urgency) | ✅ Done, tested (`-race`) | See [§8.1](#81-reminder-semantics) |
| Environment configuration + full validation | ✅ Tested | |
| AES-256-GCM vault (name as AAD) | ✅ Tested | |
| iCal parser (RFC 5545 subset) | ✅ Tested | Not yet validated against a real Brone export |
| Brone source (https only, 5 MiB limit, URL stripped from errors) | ✅ Tested | Same |
| Sync, Tasks, Reminders, Health (`app` layer) | ✅ Tested with the memory store | |
| Scheduler with panic and error recovery | ✅ Tested | |
| Indonesian presentation (WIB/WITA/WIT, reminder cards) | ✅ Tested | |
| SQLite store + migration 0001 | 🟡 Code compiles and SQL verified separately; **real integration tests not yet run** | `make integration` |
| Discord adapter (bot, guard, buttons, `/ping` `/status` `/tugas`) | 🟡 Compiled only against a `discordgo` stub; **not yet tested with real Discord** | |
| CLI (`serve`, `sync`, `secret`, `keygen`, `version`) | ✅ Structure in place | |
| Docker, Compose, CI | 🟡 Written; not yet run end to end in a real environment | |
| Documentation + 5 ADRs + roadmap + first-run | ✅ | This PRD replaces the roadmap as the product source of truth |

**Consequence:** the first implementation step is *baseline validation* (§15, M0), not new features.

---

## 7. Functional requirements

Priority legend: **M** = Must (required for its target release), **S** = Should, **C** = Could.
Status legend: ✅ in baseline, 🟡 partial, ⬜ not started.

### 7.1 Core platform (CORE)

| ID | Requirement | Pri | Release | Status |
|---|---|---|---|---|
| FR-CORE-01 | The system MUST run as a single `heed serve` process per instance, with one SQLite database and one Discord bot. | M | M1 | ✅ |
| FR-CORE-02 | Configuration MUST come from the environment (`HEED_*`), be validated in one pass at startup, and report *all* errors in a single message. | M | M1 | ✅ |
| FR-CORE-03 | Secrets (tokens, iCal URL) MUST be stored encrypted in the `secrets` table and managed through the CLI (`heed secret set\|list\|delete`, value from stdin). | M | M1 | ✅ |
| FR-CORE-04 | DB migrations MUST be embedded, run automatically at startup, be forward-only, and create a backup before any schema-changing migration. | M | M1/M8 | 🟡 (automatic ✅, backup ⬜) |
| FR-CORE-05 | The `heed sync [--check]` subcommand MUST run one sync and exit with a meaningful status code (for cron, n8n, and manual testing). | M | M1 | ✅ |
| FR-CORE-06 | A `heed healthcheck` subcommand MUST be available for Docker `HEALTHCHECK` (the distroless image has no curl), checking that the DB is open and the scheduler is alive. | S | M8 | ⬜ |
| FR-CORE-07 | A `heed backup <file>` subcommand SHOULD create a consistent database copy (for example `VACUUM INTO`) without stopping the bot. | S | M8 | ⬜ |
| FR-CORE-08 | A `heed doctor` subcommand SHOULD check configuration, Discord/Brone/Google connectivity, and bot permissions, and report suggested fixes. | S | M8 | ⬜ |
| FR-CORE-09 | Shutdown MUST be graceful: stop the scheduler, complete or cancel-with-rollback in-flight deliveries, close the DB. | M | M1 | ✅ |
| FR-CORE-10 | Logs MUST be structured (`slog`), in `text` or `json` format, with a configurable level, and contain no secrets (see NFR-SEC-03). | M | M1 | ✅ |

### 7.2 Brone task source (BRONE)

| ID | Requirement | Pri | Release | Status |
|---|---|---|---|---|
| FR-BRONE-01 | Heed MUST periodically fetch assignments and deadlines from the user's Brone iCal export URL (`HEED_SYNC_INTERVAL`, default 20 minutes, minimum 5 minutes). | M | M2 | ✅ |
| FR-BRONE-02 | Fetching MUST use `https` only, with a 5 MiB size limit, a redirect limit, and a timeout. The URL (which carries the token) MUST be stripped from all error messages. | M | M2 | ✅ |
| FR-BRONE-03 | The parser MUST handle line folding, parameters, escapes, and UTC/TZID/floating/all-day times; all-day events map to 23:59 in the user's time zone; `CANCELLED` events are dropped; HTML descriptions are sanitized. | M | M2 | ✅ |
| FR-BRONE-04 | Sync MUST be idempotent and computed by a pure function (`planSync`): insert new items, update changed ones, mark items missing from the feed as `removed`, and **reset reminder history** when a deadline changes. | M | M2 | ✅ |
| FR-BRONE-05 | An empty or invalid feed MUST **not** be treated as "every assignment was deleted"; the sync is reported as failed and existing data is kept. | M | M2 | ✅ |
| FR-BRONE-06 | **New** items whose deadline passed more than 24 hours ago (`gracePast`) MUST be ignored (not stored); items that reappear after being marked `removed` MUST be reopened; items the user marked `done`/`dismissed` MUST keep their status. | M | M2 | ✅ |
| FR-BRONE-07 | The Brone URL host SHOULD be restricted to an allowlist (default `brone.ub.ac.id`, overridable for other Moodle sites through explicit configuration). | S | M8 | ⬜ |
| FR-BRONE-08 | Heed SHOULD detect and report significant changes: deadlines moved earlier or later, new assignments appearing. | S | M3 | ⬜ |
| FR-BRONE-09 | **Optional:** Heed MAY use a Moodle web service token (if enabled by the Brone administrators) for submission status, grades, announcements, and new materials. The token is stored in the vault with read-only permissions. | C | M7 | ⬜ (depends on [S-2](#mandatory-research-spikes-before-implementation)) |
| FR-BRONE-10 | Assignments known to be "submitted" (when FR-BRONE-09 exists) SHOULD be marked done automatically and their reminders stopped. | S | M7 | ⬜ |

### 7.3 Reminder engine (REM)

| ID | Requirement | Pri | Release | Status |
|---|---|---|---|---|
| FR-REM-01 | Reminder offsets MUST be configurable (default `3d,1d,3h`). | M | M2 | ✅ |
| FR-REM-02 | Evaluation MUST produce **at most one reminder per item per evaluation**: the most urgent offset; every elapsed offset is also marked sent to prevent back-to-back duplicates. | M | M2 | ✅ |
| FR-REM-03 | Quiet hours (default 23:00–06:00, user time zone) MUST defer reminders; deadlines within `HEED_QUIET_URGENT_WITHIN` (default 2 hours) MUST still be delivered. | M | M2 | ✅ |
| FR-REM-04 | Snooze MUST be bounded: not past `deadline − 5 minutes`, maximum 7 days. When a snooze ends there MUST be a "snooze ended" reminder. | M | M2 | ✅ |
| FR-REM-05 | Delivery MUST follow *mark → send → rollback on failure* so a send failure never loses a reminder, and rollback MUST still run when the context is cancelled during shutdown (`context.WithoutCancel`). | M | M2 | ✅ |
| FR-REM-06 | A reminder MUST be a card (embed) with title, course, relative and absolute deadline (WIB/WITA/WIT), a link to Brone, a color matching urgency, and action buttons. | M | M2 | ✅ |
| FR-REM-07 | A reminder MUST mention the owner if `HEED_DISCORD_OWNER_ID` is set, and MUST **not** trigger `@everyone`/`@here`/role mentions (restricted AllowedMentions). | M | M2 | 🟡 (reminder cards ✅: only the owner may be mentioned; other non-reminder messages MUST use empty `AllowedMentions` by default) |
| FR-REM-08 | Offsets and quiet hours SHOULD be changeable through a command (`/pengaturan`) and stored in the DB, overriding environment defaults. | S | M3 | ⬜ |
| FR-REM-09 | Reminders for personal tasks (`/todo`) and Calendar events MUST use the same engine (one abstract `Item`, different `Source`). | M | M3–M5 | ⬜ |
| FR-REM-10 | Escalation for very close, unhandled deadlines SHOULD be configurable (for example repeat every 30 minutes in the final hour), off by default. | C | M8+ | ⬜ |

### 7.4 Discord interface (DSC)

| ID | Requirement | Pri | Release | Status |
|---|---|---|---|---|
| FR-DSC-01 | The bot MUST serve only **one channel** (`HEED_DISCORD_CHANNEL_ID`) and, when set, **one user** (`HEED_DISCORD_OWNER_ID`). Interactions outside that scope MUST be rejected ephemerally without leaking data. | M | M1 | ✅ |
| FR-DSC-02 | Slash commands MUST be registered on `ready`; if `HEED_DISCORD_GUILD_ID` is set, they are registered per guild (appearing immediately). | M | M1 | ✅ |
| FR-DSC-03 | Interactions MUST be acknowledged in < 3 seconds; long-running work uses a deferred response followed by an edit. | M | M2 | 🟡 |
| FR-DSC-04 | Buttons use the custom ID `item:<id>:<action>`; after an action, the message MUST be updated and its components explicitly removed. | M | M2 | ✅ |
| FR-DSC-05 | Buttons on stale messages (item already done or deleted) MUST be handled with a clear message, not an error. | M | M2 | 🟡 |
| FR-DSC-06 | The bot MUST request only minimum permissions: send messages, embeds, slash commands. **No** Administrator and **no** privileged intents. | M | M1 | ✅ (document) |
| FR-DSC-07 | Rate limits and Discord outages MUST not corrupt data (see FR-REM-05) and are retried on the next evaluation. | M | M2 | ✅ |
| FR-DSC-08 | `/bantuan` SHOULD show the list of commands and the status of enabled features. | S | M3 | ⬜ |

**Slash commands (reference).** User-facing names are in Indonesian, except `/ask`.

| Command | Function | Release |
|---|---|---|
| `/ping` | Liveness check | M1 ✅ |
| `/status` | Sync health, open assignment count, last sync time | M1 ✅ |
| `/tugas [rentang]` | Upcoming assignments (`hari-ini`, `minggu-ini`, `semua`, and so on) with action buttons | M2 ✅ |
| `/sinkron` | Force a sync now | M3 |
| `/brief` | Show the morning brief now | M3 |
| `/pengaturan` | View and change offsets, quiet hours, brief time, time zone | M3 |
| `/todo tambah\|daftar\|selesai\|hapus` | Personal tasks | Post-M3 |
| `/kalender daftar\|tambah\|ubah\|hapus` | Google Calendar event CRUD | M4–M5 |
| `/kalender undang`, `/rsvp` | Invitations and responses | M6 |
| `/jadwal` | Today's or this week's class schedule | M7 (conditional) |
| `/presensi` | Attendance status and confirmation | M7 (conditional) |
| `/bantuan` | Help | M3 |
| `/ask <question>` | Conversational agent | M9 |

### 7.5 Morning brief and settings (BRIEF, SET) — M3

| ID | Requirement | Pri |
|---|---|---|
| FR-BRIEF-01 | At a configurable time (default 06:30 in the user's time zone), Heed MUST send a single summary message: assignments due today and in the next 3 days, today's Calendar events (when connected), and the number of overdue assignments. | M |
| FR-BRIEF-02 | The brief MUST be skipped (no empty message) when there is nothing meaningful, unless the user enables "always send". | S |
| FR-BRIEF-03 | The brief MUST respect quiet hours and be idempotent per day (never sent twice, even after a restart). | M |
| FR-SET-01 | User settings (offsets, quiet hours, brief time, time zone, mention level) MUST be stored in the `settings` table and validated with the same rules as the environment. | M |
| FR-SET-02 | Precedence MUST be: DB settings > environment > defaults. `/pengaturan reset` restores environment or default values. | M |
| FR-SET-03 | Settings changes MUST take effect on the next reminder evaluation without a restart. | M |

### 7.6 Health and operations (OPS) — M3/M8

| ID | Requirement |
|---|---|
| FR-OPS-01 | After `N` (default 3) consecutive sync failures, Heed MUST notify the owner once (not repeatedly) with an actionable cause (for example "URL expired, replace it with `heed secret set …`"). On recovery there MUST be a short recovery message. |
| FR-OPS-02 | The `sync_runs` table MUST record every sync (time, source, result, insert/update/remove counts, duration, secret-free error code). |
| FR-OPS-03 | `/status` MUST show the last successful sync and the number of consecutive failures. |
| FR-OPS-04 | Heed SHOULD be able to export user data (`heed export`) as JSON for portability. |

### 7.7 Personal tasks (TODO) — post-M3

| ID | Requirement | Pri |
|---|---|---|
| FR-TODO-01 | Users MUST be able to add personal tasks (title, optional deadline, notes) through `/todo tambah` with clear date parsing (explicit formats plus keywords such as "besok 14.00"). | S |
| FR-TODO-02 | Personal tasks MUST use the same `Item` and reminder engine with `Source = "personal"`. | S |
| FR-TODO-03 | `/tugas` MUST show Brone and personal tasks together, with a source marker. | S |

### 7.8 Google Calendar (CAL) — M4–M6

**Product prerequisite:** *per-person* OAuth using the user's own OAuth client (not a shared client).
Minimum scope: `calendar.events` (plus a calendar-list read scope if needed; to be decided in M4).
The consent screen MUST be in **Production** status (Testing + External mode makes refresh tokens
expire within 7 days).

| ID | Requirement | Pri | Release |
|---|---|---|---|
| FR-CAL-01 | The authorization flow MUST be completable on a headless machine (for example device flow or copy-paste code), without a public web server. The refresh token is stored in the vault. | M | M4 |
| FR-CAL-02 | `/kalender daftar [rentang]` MUST show events from the selected calendar with the correct time zone and all-day handling. | M | M4 |
| FR-CAL-03 | `/kalender tambah` MUST create an event (title, start, end or duration, target calendar, location, description) after a **preview and button confirmation**. | M | M4 |
| FR-CAL-04 | `/kalender ubah` and `/kalender hapus` MUST ask for confirmation and handle recurring events (this instance only / entire series) explicitly. | M | M5 |
| FR-CAL-05 | Multiple calendars MUST be supported through **aliases** in configuration or settings (for example `pribadi`, `kita`, `kampus`). The API access role (`accessRole`) MUST be respected: `reader` calendars cannot be written and the UI MUST explain this. | M | M5 |
| FR-CAL-06 | Heed MUST sync calendar events periodically (incremental `syncToken` when available), detect changes and cancellations, and report relevant changes. | S | M5 |
| FR-CAL-07 | Google event reminders SHOULD be mirrored to Discord through the reminder engine (`Source = "gcal"`), using the event's own offsets when present and the default offsets otherwise. | S | M5 |
| FR-CAL-08 | Users MUST be able to invite attendees (email or aliased contacts) to an event and choose whether Google sends invitation emails. | M | M6 |
| FR-CAL-09 | RSVP: Heed MUST show the status of received invitations and let the user accept, decline, or tentatively accept with buttons, and show attendee RSVP status on events they created. | S | M6 |
| FR-CAL-10 | Sharing model: support **two patterns** without forcing either: (a) a shared calendar already shared in Google ("Kita"), (b) events on one's own calendar with invitations. The user chooses through an alias or option when adding. | M | M6 |
| FR-CAL-11 | Contacts: a list of aliased contacts (name → email) stored in the DB for quick invitations; Google Contacts is not read in version 1.0. | S | M6 |
| FR-CAL-12 | API errors (quota, revoked token, 403 access) MUST be translated into actionable messages; a revoked token MUST trigger an owner notification (FR-OPS-01). | M | M4 |

### 7.9 SIAM: schedule and attendance (SIAM) — M7, **conditional**

> **Warning.** The attendance mechanism, the presence of captchas, and whether automated access is
> permitted on SIAM are **not yet validated**. UB documentation states that attendance is opened and
> closed by lecturers through campus systems (for example SIADO/Gapura Apps), so some attendance may
> not exist in SIAM at all. This entire section depends on the results of **Spikes S-1 and S-3**
> ([§17](#mandatory-research-spikes-before-implementation)). If the spikes conclude that automation
> is infeasible, unsafe, or violates campus rules, Heed builds **Tier A** only.

Heed defines **three capability tiers** behind an `Attendance` port, implemented incrementally:

| Tier | Capability | Credentials | Risk |
|---|---|---|---|
| **A — Reminder + link** | From the class schedule (calendar, iCal, or manual import), Heed reminds "class X starts at …, attendance usually opens now" with a link button to the official attendance page. | None | Low |
| **B — Detection** | Heed detects that attendance is open and notifies the user. | Requires a SIAM session or account | Medium |
| **C — Confirm then submit** | After the user presses a confirmation button for a specific session, Heed submits attendance on their behalf. | Requires a SIAM session or account | High |

| ID | Requirement | Pri | Tier |
|---|---|---|---|
| FR-SIAM-01 | Heed MUST provide Tier A without UB credentials, using schedule data available through safe channels. | M | A |
| FR-SIAM-02 | If Tier B/C is built, SIAM credentials are **optional** (explicit per-instance opt-in), stored only in the encrypted vault, with a clear warning at `heed secret set` and in the documentation. An alternative (importing a short-lived session cookie) MUST be evaluated in Spike S-1. | M | B/C |
| FR-SIAM-03 | Heed **NEVER** submits attendance without a confirmation button press from the owner for **that specific session** at that moment. There is no "automatic" mode, no scheduled submission, and no bulk confirmation. | M (invariant) | C |
| FR-SIAM-04 | Heed does **NOT** spoof location, device, or identity, does not solve captchas, and does not bypass access controls. If SIAM requests a captcha or OTP, Heed hands control back to the user with a link. | M (invariant) | B/C |
| FR-SIAM-05 | Every attendance attempt MUST be recorded in `attendance_audit` (time, session, result, no secrets) and shown through `/presensi riwayat`. | M | C |
| FR-SIAM-06 | To limit impact if SIAM changes or rejects requests, the adapter MUST fail safely ("cannot confirm attendance, open this link"), MUST not retry aggressively, and MUST respect rate limits. | M | B/C |
| FR-SIAM-07 | `/jadwal` SHOULD show the class schedule (today or this week) from a valid source (SIAM if Spike S-1 approves, or an import). | S | A |
| FR-SIAM-08 | Attendance summaries and minimum-attendance warnings (for example 75%; check faculty rules) SHOULD be available if the data can be obtained safely. | C | B |
| FR-SIAM-09 | Repeated login failures MUST be stopped automatically (to avoid account lockout) and reported to the owner. | M | B/C |

### 7.10 Gmail (MAIL) — post-1.0

Not part of 1.0. Initial requirements for planning:

| ID | Requirement | Pri |
|---|---|---|
| FR-MAIL-01 | Read-only by default (minimal scope); no sending or deleting email in v1. | M |
| FR-MAIL-02 | Notifications for important email based on explicit user rules (sender, label, keyword), not "the AI decides". | S |
| FR-MAIL-03 | Email bodies are not stored permanently; only the minimum metadata needed for deduplication. | M |
| FR-MAIL-04 | Re-verify Google's sensitive and restricted scope policy for self-owned OAuth clients when this phase starts. | M |

### 7.11 `/ask` agent, API, and MCP (AGT) — M9

Design details are in the existing `agent.md`; requirement summary:

| ID | Requirement | Pri |
|---|---|---|
| FR-AGT-01 | `/ask` MUST live in the same repository and use the same **use cases** as slash commands through a tool registry (`internal/agent/tools`). There is no parallel data path. | M |
| FR-AGT-02 | Tools MUST be grouped into permission tiers: **read** (free), **write** (requires button confirmation and an impact preview), **forbidden** (never exposed to the agent). **Attendance is forbidden** for the agent. | M |
| FR-AGT-03 | Untrusted content (assignment titles and descriptions, email bodies, event names) MUST be treated as data, not instructions (prompt injection mitigation): clearly framed in the prompt, and unable to trigger write tools without human confirmation. | M |
| FR-AGT-04 | The LLM provider MUST be replaceable through the `internal/llm` port (hosted or local); the API key is stored in the vault; token and cost limits and rate limits are configurable. | M |
| FR-AGT-05 | An optional local webhook/HTTP API (token authentication, bound to localhost by default) SHOULD expose use cases for n8n and automation; disabled by default. | S |
| FR-AGT-06 | Heed MAY expose read use cases as a local MCP server. | C |

### 7.12 Additional feature backlog

Ordered by value (from the roadmap); all are **Could/Should** post-1.0 unless promoted:

1. Personal `/todo` (promoted to Should, §7.7)
2. Attendance summary and attendance threshold warnings
3. Brone course updates: new materials, lecturer announcements, quizzes opening and closing, grades published
4. Academic calendar: KRS deadlines, tuition (UKT) payments, midterm and final exam schedules with countdowns
5. Automatic study blocks ahead of large deadlines; weekly summary on Sunday evening
6. Thesis tracker: milestones, supervision schedule, revision reminders
7. Free-time finder ("when am I free for 2 hours this week?") using tasks and calendar

### 7.13 Migration and naming (MIG)

| ID | Requirement | Pri | Release |
|---|---|---|---|
| MIG-1 | The project MUST be renamed from `ubot` to **Heed** throughout: Go module path, binary name (`heed`), environment prefix (`HEED_`), Docker image/service/volume names, CI workflow, README, ADRs, and all documents. | M | M0 |
| MIG-2 | During the transition, the configuration loader SHOULD read `UBOT_*` as deprecated aliases with a log warning, removed in the next release. (Relevant only if instances are already running.) | S | M0 |
| MIG-3 | A `LICENSE` file MUST be added before the repository is made public (see D-1). The README MUST include the statement: *"Independent project, not affiliated with Universitas Brawijaya."* | M | M0 |

---

## 8. Key behavior specifications

### 8.1 Reminder semantics

This section is normative; the implementation lives in `internal/reminder` as the pure function
`Evaluate(policy, now, items, sent) []Decision`. Every rule change MUST be accompanied by tests.

1. **Candidates.** `Active()` items (status `open`) with a deadline in the future or within the urgency window.
2. **Offsets.** For each offset `o` whose trigger time (`deadline − o`) is ≤ `now` and not yet recorded as sent, that offset has "fired".
3. **One per evaluation.** Among the fired offsets, choose the **most urgent** (smallest offset). Send one reminder; mark *all* fired offsets as sent.
4. **Quiet hours.** When `now` falls within quiet hours: defer (do not mark) unless the remaining time is ≤ `UrgentWithin`.
5. **Snooze.** Items with `SnoozedUntil > now` are skipped. When `SnoozedUntil ≤ now`, send a "snooze ended" reminder and clear the snooze (`ClearSnooze`). Snooze is clamped to `deadline − 5m` and a maximum of 7 days; outside that → `ErrInvalidSnooze` / `ErrTooCloseToDeadline`.
6. **Deadline changes.** When a deadline changes at the source, the item's reminder history is reset (`ResetReminders`) so offsets are recomputed.
7. **Delivery order.** `MarkSent` → `Notifier.Send` → on failure `Unmark` (with a context that is not cancelled during shutdown).
8. **Determinism.** Only `Clock` provides time; there is no `time.Now()` in the core.

**Acceptance examples.**

- *Given* an assignment due Friday 23:59, *when* it is Tuesday 23:59 (3d offset) and not quiet hours, *then* exactly one "3 days" reminder is sent.
- *Given* the bot was down for 2 days and comes back Thursday 12:00 (3d and 1d offsets elapsed, 3h not yet), *then* only one reminder (the most urgent, 1d) is sent, and 3d is marked sent.
- *Given* it is 01:00 and the deadline is 05:00 (4 hours away), *then* the reminder is deferred until 06:00 because > 2 hours; *given* a 02:30 deadline, *then* it is sent immediately (≤ 2 hours).
- *Given* the user snoozes 3 hours and the deadline is 2 hours away, *then* the snooze is rejected or clamped and the user is informed.
- *Given* a lecturer extends a deadline, *then* offsets are recomputed from the new deadline.

### 8.2 Sync semantics

1. Fetch feed → parse → plan (`planSync`, pure) → apply atomically (`ItemRepository.Apply(ChangeSet)`) in one transaction.
2. Empty or invalid feed → failure, nothing deleted (FR-BRONE-05).
3. `open` items missing from a **non-empty** feed whose deadline is still ahead → marked `removed` (reminders stop); if the deadline has passed, they are left alone. `removed` items that reappear → reopened. New items with a deadline more than 24 hours in the past (`gracePast`) are ignored.
4. Items the user marked (`done`/`dismissed`) **keep** their status on subsequent syncs (current behavior). Whether a significant deadline change should reopen a `done` item is undecided; the rule MUST be set in ADR 0008 before M3 (D-5).
5. Sync records `sync_runs` (FR-OPS-02) and updates `Health`.

### 8.3 Write-action confirmation flow

Every action that changes an external system (Calendar events, invitations, attendance, and agent write tools) follows the same pattern:

1. Parse and validate the intent.
2. Show a **preview** of the impact (what will be created, changed, or deleted, with absolute times and time zone).
3. Ask for button confirmation (✅ Continue / ✖ Cancel), expiring after 5 minutes.
4. Execute only if the person pressing is the owner and the preview is still valid (intent hash matches).
5. Record an audit entry; report the result with a link to the object.

### 8.4 New user setup flow (UX reference)

1. Create a Discord application and bot, enable Developer Mode, copy the channel, user, and server IDs.
2. `heed keygen` → fill in `.env`.
3. In Brone: export calendar → copy URL → `heed secret set brone_ical_url` (stdin).
4. `docker compose up -d`.
5. `/ping` then `/status` → must show the first successful sync.
6. `heed doctor` checks everything and shows the next step.

Criterion: ≤ 30 minutes for a non-developer user (metric §3.3).

---

## 9. Non-functional requirements

### 9.1 Security (NFR-SEC)

| ID | Requirement |
|---|---|
| NFR-SEC-01 | All secrets at rest are encrypted with AES-256-GCM; the secret name is used as AAD so blobs cannot be moved between names. The 32-byte key comes from `HEED_ENCRYPTION_KEY` (base64) and is never stored in the DB. |
| NFR-SEC-02 | A unique nonce per encryption; decryption failures reveal no detail (no oracle). |
| NFR-SEC-03 | No secrets in logs, error messages, Discord embeds, or stack traces. There MUST be tests that *fuzz* the main error paths and verify no token or URL leaks (for example `withoutURL`). |
| NFR-SEC-04 | The container runs as non-root on a distroless image with a read-only filesystem, `cap_drop: ALL`, `no-new-privileges`, and a named data volume. |
| NFR-SEC-05 | Minimal network surface: egress only to Discord, Brone (host allowlist), Google (when enabled), and the LLM (when enabled). No inbound ports by default. |
| NFR-SEC-06 | Content from external sources (titles, descriptions) MUST be sanitized before display: length limits, mass mentions removed, dangerous markdown neutralized; `AllowedMentions` MUST be restricted to the owner only. |
| NFR-SEC-07 | Dependencies MUST be scanned (govulncheck and automated updates in CI); versions are pinned through `go.sum`; releases are signed and ship with an SBOM (M8). |
| NFR-SEC-08 | Confirmation of sensitive actions MUST be validated server-side (user ID + intent token), not merely by relying on the button. |

### 9.2 Privacy (NFR-PRIV)

| ID | Requirement |
|---|---|
| NFR-PRIV-01 | Data stays on the user's machine; no telemetry, analytics, or "phone home" calls. |
| NFR-PRIV-02 | Data minimization: store only what is required (title, deadline, link, status). Email bodies and course materials are not stored permanently. |
| NFR-PRIV-03 | Users can delete all their data (`heed purge` or deleting the volume) and export it (`heed export`). |
| NFR-PRIV-04 | When `/ask` uses a hosted LLM, the documentation MUST explain what data is sent to the third party, and context MUST be minimized. |

### 9.3 Reliability (NFR-REL)

| ID | Requirement |
|---|---|
| NFR-REL-01 | Reminders are *at-least-once with deduplication*: send failures never lose a reminder; deduplication prevents duplicates (UNIQUE on the sent history). |
| NFR-REL-02 | Every scheduled job MUST recover from panics and errors without stopping the process; errors are logged and counted. |
| NFR-REL-03 | Sync must not corrupt data on partial failure (atomic transactions). |
| NFR-REL-04 | Restarting at any time is safe: no important state lives only in memory. |
| NFR-REL-05 | External dependencies fail in isolation: Brone being down does not kill the bot; Discord being down does not delete reminders. |
| NFR-REL-06 | Exponential backoff with jitter for network retries; honor `Retry-After`. |

### 9.4 Performance and resources (NFR-PERF)

| ID | Requirement |
|---|---|
| NFR-PERF-01 | Runs comfortably on a 512 MiB / 1 vCPU VPS or a Raspberry Pi; idle memory < 100 MiB. |
| NFR-PERF-02 | A single SQLite connection (WAL mode) is sufficient; primary queries are indexed for a scale of ≤ 10,000 items. |
| NFR-PERF-03 | Local slash commands respond with p95 < 1 second; every interaction is acknowledged in < 3 seconds. |
| NFR-PERF-04 | Minimum sync interval of 5 minutes to respect Brone; no parallel calls to the same source. |

### 9.5 Operability and observability (NFR-OPS)

| ID | Requirement |
|---|---|
| NFR-OPS-01 | Structured logs with correlation fields (`run_id`, `source`, `item_id`) and durations. |
| NFR-OPS-02 | `/status` and `heed doctor` provide actionable diagnoses (what is wrong and what to do). |
| NFR-OPS-03 | Optional Prometheus metrics (disabled by default) SHOULD be available for users who want them. |
| NFR-OPS-04 | Upgrades: swap the image or tag, automatic migrations, automatic backup before migration; versions follow SemVer and a `CHANGELOG`. |

### 9.6 Maintainability (NFR-MAINT)

| ID | Requirement |
|---|---|
| NFR-MAINT-01 | The hexagonal architecture is enforced: core packages do not import adapters; third-party dependencies appear only in `internal/adapters/*` and `internal/store/*` (enforced by an import test or linter). |
| NFR-MAINT-02 | Standard library first: new dependencies require written justification (an ADR or PR note). |
| NFR-MAINT-03 | Every significant architectural decision is recorded as a numbered ADR. |
| NFR-MAINT-04 | `gofmt`, `go vet`, and `staticcheck`/`golangci-lint` are clean; test coverage of core packages ≥ 85%. |

### 9.7 Localization (NFR-I18N)

| ID | Requirement |
|---|---|
| NFR-I18N-01 | User-facing text is in Indonesian, centralized in a single presentation package so it is easy to replace or add languages (English post-1.0). |
| NFR-I18N-02 | The user's time zone is configurable (default `Asia/Jakarta`); display as WIB/WITA/WIT; all times are stored as Unix seconds UTC. |
| NFR-I18N-03 | DST is irrelevant in Indonesia, but the code MUST be correct for DST zones (tested with other zones). |

### 9.8 Portability

| ID | Requirement |
|---|---|
| NFR-PORT-01 | A single static binary (CGO disabled; pure-Go SQLite `modernc.org/sqlite`); multi-arch Docker image (amd64, arm64). |
| NFR-PORT-02 | Can run without Docker (binary + `.env` + example systemd unit). |

---

## 10. Architecture

### 10.1 Style

Hexagonal (ports and adapters) with a **standard-library-first** core. The rationale and
consequences are recorded in ADR 0002; the "Go core, optional n8n" decision is in ADR 0003.

```
                    ┌──────────────────────────── cmd/heed ────────────────────────────┐
                    │  composition root: config → store → sources → app → adapters     │
                    └───────────────────────────────┬──────────────────────────────────┘
                                                    │
        ┌───────────────────────────────────────────▼───────────────────────────────────────┐
        │                                    internal/app                                   │
        │   Syncer · Reminders · Tasks · Health · (Brief, Settings, Calendar, Attendance…)  │
        └───────┬───────────────────────────┬──────────────────────────────┬────────────────┘
                │ uses                      │ uses                         │ uses
        ┌───────▼────────┐          ┌───────▼────────┐            ┌────────▼────────┐
        │ internal/domain│          │internal/reminder│           │ internal/present │
        │ Item, Status   │          │ Evaluate (pure) │           │ ID text, cards   │
        └────────────────┘          └────────────────┘            └──────────────────┘
                │ defined by
        ┌───────▼────────────────────────────────────────────────────────────────────────────┐
        │                                 internal/ports                                      │
        │  Source · ItemRepository · ReminderLog · Notifier · secrets.Store · (Calendar, …)   │
        └───────▲──────────────────▲───────────────────▲──────────────────▲───────────────────┘
                │ implemented by   │                   │                  │
        ┌───────┴──────┐   ┌───────┴───────┐   ┌───────┴───────┐   ┌──────┴───────────┐
        │ adapters/    │   │ store/sqlite  │   │ source/brone  │   │ adapters/google, │
        │ discord      │   │ store/memory  │   │ (iCal, Moodle │   │ siam, llm, http  │
        │ (discordgo)  │   │               │   │  WS)          │   │ (post-M3)        │
        └──────────────┘   └───────────────┘   └───────────────┘   └──────────────────┘
```

### 10.2 Package layout (target)

```
cmd/heed/                 main, serve, ctl (secret/keygen/sync/doctor/backup/export), runtime (composition root)
internal/domain/          Item, Status, domain errors
internal/clock/           Clock, Real, Fake
internal/reminder/        Policy, Decision, Evaluate  (pure)
internal/ports/           cross-layer interfaces
internal/app/             use cases: Sync, Tasks, Reminders, Health, Brief, Settings, Calendar, Attendance
internal/config/          environment parsing and validation
internal/secrets/         Box (AES-GCM), Vault, Store
internal/ical/            RFC 5545 parser (subset)
internal/source/brone/    Brone source (iCal; optional Moodle WS)
internal/scheduler/       Every(...) with recovery
internal/present/         Indonesian text and card formatting
internal/store/memory/    test implementation
internal/store/sqlite/    production implementation + migrations/
internal/adapters/discord/  bot, guard, components, commands
internal/adapters/google/   OAuth + Calendar (+ Gmail later)          [M4+]
internal/adapters/siam/     attendance and schedule adapter           [M7, conditional]
internal/llm/               port + LLM provider adapters              [M9]
internal/agent/, agent/tools/  agent orchestration + tool registry    [M9]
internal/api/               optional HTTP/webhook                     [M9]
docs/                       architecture, adr/, first-run, PRD (this document)
```

### 10.3 Primary ports

| Port | Responsibility | Implementation |
|---|---|---|
| `Source` | Fetch a snapshot of items from an external system (`Fetch(ctx) (items, err)`) | `source/brone`, later `google` (events), `personal` |
| `ItemRepository` | Read items; apply an atomic `ChangeSet`; change status and snooze | `store/sqlite`, `store/memory` |
| `ReminderLog` | `SentForActive`, `MarkSent`, `Unmark` | Same |
| `Notifier` | Send reminders and messages to the user | `adapters/discord` |
| `secrets.Store` | `GetSecret/PutSecret/DeleteSecret/ListSecrets` | Same |
| `Calendar` (new) | List/Create/Update/Delete/Invite/RSVP | `adapters/google` |
| `Attendance` (new) | `Schedule`, `DetectOpen`, `Submit` (per Tier A/B/C) | `adapters/siam` |
| `LLM` (new) | Chat and tool calling | `llm/*` |

### 10.4 Primary data flows

**Sync → reminder → action:**

```
Scheduler ──tick──▶ Syncer.Run ──▶ Source.Fetch ──▶ planSync(pure) ──▶ Repo.Apply(ChangeSet)
Scheduler ──tick──▶ Reminders.Tick ──▶ Repo.ListActive + Log.SentForActive ──▶ Evaluate(pure)
        ──▶ for each Decision: Log.MarkSent ──▶ Notifier.Send ──(failure)──▶ Log.Unmark
Discord ──button──▶ guard.Authorized ──▶ Tasks.Complete/Snooze/Dismiss ──▶ edit message
```

### 10.5 Technology

| Aspect | Choice | Rationale |
|---|---|---|
| Language | Go ≥ 1.24 | Owner preference, static binary, simple concurrency |
| Discord | `github.com/bwmarrin/discordgo` (adapter only) | Mature, slash commands + components |
| DB | SQLite via `modernc.org/sqlite` (pure Go), WAL, 1 connection | No CGO, single file, sufficient for single-person scale |
| Encryption | Standard library `crypto/aes` + GCM | No dependency |
| iCal | In-house parser (subset) | Zero dependencies, controlled behavior |
| Container | Multi-stage → distroless nonroot | Small attack surface |
| CI | GitHub Actions: tidy check, gofmt, vet, `test -race`, integration, Docker build | |
| Low-code | n8n **optional**, only through API/webhook (M9) | n8n uses a *fair-code* license (not OSI) and has no reliable native Discord trigger |

### 10.6 Existing architecture decisions (ADRs)

| ADR | Title |
|---|---|
| 0001 | One instance per person (single-tenant) |
| 0002 | Hexagonal and standard library first |
| 0003 | Go core, optional n8n |
| 0004 | Reminder semantics |
| 0005 | Secrets and credentials |

ADRs to be written: 0006 attendance source/SIAM (spike results), 0007 headless Google OAuth model,
0008 sync policy for user-modified items, 0009 agent governance and tool tiers, 0010 license.

---

## 11. Data model

### 11.1 Existing (migration 0001)

| Table | Key columns | Constraints |
|---|---|---|
| `items` | `id`, `source`, `external_id`, `title`, `course`, `url`, `description`, `due_at`, `status`, `snoozed_until`, `first_seen_at`, `updated_at` | `UNIQUE(source, external_id)`, `CHECK(status IN ('open','done','dismissed','removed'))` |
| `reminders_sent` | `item_id`, `offset`, `sent_at`, … | FK → `items` `ON DELETE CASCADE`, unique per (item, offset) |
| `secrets` | `name`, `blob` | Name validated (`ValidName`) |

All timestamps are **Unix seconds (UTC)**.

### 11.2 Planned additions (finalized in migration files)

| Table | Purpose | Milestone |
|---|---|---|
| `settings` | Key/value user settings | M3 |
| `sync_runs` | Sync history (source, result, counts, duration, error code) | M3 |
| `outbox`/`notification_log` | (Optional) tracing of sent messages and daily brief messages | M3 |
| `calendar_accounts` | Connected Google accounts (secret reference, scope, status) | M4 |
| `calendar_aliases` | Alias → calendar ID, `accessRole`, color | M5 |
| `event_links` | `Item` ↔ Google event ID mapping, `etag`, `syncToken` | M5 |
| `contacts` | Contact alias → email | M6 |
| `attendance_audit` | Attendance attempt audit | M7 (conditional) |
| `agent_audit` | Agent tool call audit | M9 |

**Migration rules.** Forward-only; one file per change; every migration tested against a DB
containing realistic data (fixtures) in integration tests; automatic backup before applying a migration.

---

## 12. Configuration, secrets, and deployment

### 12.1 Configuration (environment)

The prefix changes from `UBOT_` to `HEED_` (MIG-1). The full list is in Appendix A. Principle: the
environment is only for bootstrap and rarely changed values; settings users change often live in
the DB (`/pengaturan`).

### 12.2 Secrets

| Secret name | Contents | How to set | Milestone |
|---|---|---|---|
| `brone_ical_url` | Brone calendar export URL (carries a token) | `heed secret set brone_ical_url` | M2 ✅ |
| `google_oauth_client` | User-owned client ID and secret | `heed secret set …` | M4 |
| `google_refresh_token` | Refresh token | Automatic after authorization | M4 |
| `moodle_ws_token` | Moodle web service token | CLI | M7 (optional) |
| `siam_credentials` | **Optional**, only if Tier B/C is approved | CLI + warning | M7 (conditional) |
| `llm_api_key` | LLM provider key | CLI | M9 |

The encryption key (`HEED_ENCRYPTION_KEY`) is **not** in the DB. Losing the key means every secret
is unrecoverable; the documentation MUST stress backing up the key separately from the DB backup.

### 12.3 Deployment

- **Primary:** `docker compose up -d` with a distroless image, read-only filesystem, and named volume.
- **Without Docker:** binary + `.env` + example systemd unit.
- **Two instances on one server (the repository owner's case):** two separate directories/`env`
  files and two Compose projects (`docker compose -p heed-a …`, `-p heed-b …`), each with its own
  Discord bot, channel, volume, and key.

```yaml
# Short example: two fully isolated instances
# heed-a/.env  → bot A, channel A, key A     (volume: heed-a_data)
# heed-b/.env  → bot B, channel B, key B     (volume: heed-b_data)
# Run:  (cd heed-a && docker compose -p heed-a up -d)
#       (cd heed-b && docker compose -p heed-b up -d)
```

- **Upgrades:** `docker compose pull && docker compose up -d`; automatic migrations with backup.
- **Backups:** `heed backup` + a separate copy of the key; restore by replacing the DB file while the bot is stopped.

---

## 13. Security and privacy

### 13.1 Assets and trust boundaries

Assets: Discord bot token, Brone iCal URL (token), Google refresh token, (optional) SIAM/Moodle
credentials, the assignment and schedule database, and the encryption key. Trust boundaries: the
user's server ↔ Discord/Brone/Google/LLM; the user ↔ other members of the Discord server.

### 13.2 Threat model (summary)

| # | Threat | Impact | Mitigation |
|---|---|---|---|
| T1 | Discord bot token leaked | Another party controls the bot | Environment only on the server; `.gitignore`/secret scanning; rotation guide; channel + user guard still limits actions |
| T2 | Brone iCal URL leaked | Assignments readable | Stored encrypted; stripped from errors and logs; rotatable in Brone via "reset token"; read only |
| T3 | Database stolen | Assignment metadata leaked; secrets encrypted | AES-GCM; key separate from the DB; strict file permissions |
| T4 | Encryption key + DB leaked | All secrets exposed | Key not on the same volume as backups; rotation guide (`heed secret rekey`, Could) |
| T5 | Other Discord server members press buttons or run commands | Unauthorized actions | `Authorized(cfg, channelID, userID)`; server-side validation; private channel |
| T6 | Brone or email content contains mass mentions or malicious markdown | Spam or deception | Sanitization + restricted `AllowedMentions` (NFR-SEC-06) |
| T7 | Prompt injection through assignment titles or email (M9) | Agent performs unwanted actions | Tool tiers, human confirmation, content as data, attendance tool forbidden (FR-AGT-02/03) |
| T8 | Attendance abuse (by the user or a third party controlling the bot) | Academic misconduct | Per-session confirmation, no automation, audit, not exposed to the agent, SIAM credentials opt-in |
| T9 | SSRF through a configurable source URL | Internal network access | https only, default host allowlist, reject private/loopback addresses on resolution |
| T10 | Dependency supply chain | Malicious code | `go.sum`, govulncheck, controlled updates, SBOM, minimal image |
| T11 | SIAM account lockout from repeated logins | User locked out | Stop after N failures (FR-SIAM-09), no aggressive retries |
| T12 | Malicious redirects or large responses from a source | DoS or leakage | 5 MiB limit, redirect limit, timeout, content type checked |

### 13.3 Secure development practices

Mandatory review for any code touching secrets or the network; "no-leak" tests; no `fmt.Println`
of secrets; errors wrapped without URLs or tokens; secret scanning in CI; a vulnerability reporting
policy (`SECURITY.md`) before public release.

---

## 14. Testing and quality strategy

| Layer | Approach | Tools |
|---|---|---|
| Pure units | Table tests for `reminder`, `planSync`, `present`, `config`, `ical`, `secrets`; fake `Clock` | `go test -race` |
| Property/fuzz | iCal parser, duration/offset/quiet-hours parsers, `/todo` date parser | `go test -fuzz` |
| Use cases | `app` with the memory store + fake Notifier; multi-step scenarios (sync → reminder → snooze → deadline change) | `go test` |
| Adapter contracts | Shared contract tests for `ItemRepository`/`ReminderLog` run against both `memory` **and** `sqlite` | `integration` build tag |
| Discord adapter | Guard and component tests; testing on a real (staging) Discord server before release | Guided manual + checklist |
| Brone source | Real (anonymized) export fixtures and `httptest` for failures, redirects, and size | `go test` |
| Mutation | Verify tests actually catch regressions in reminder rules (for example context rollback) | Manual/`go-mutesting` |
| Security | No-leak tests, guard tests, govulncheck, secret scanning | CI |
| Acceptance (E2E) | `docs/first-run.md` checklist script on a staging instance | Guided manual |
| Performance | Benchmark `Evaluate` with 10,000 items; measure idle memory | `go test -bench` |

**Definition of Done** for every feature: requirements with IDs mapped to tests; `make check` green;
documentation and (when needed) an ADR updated; no secrets in logs (tested); tested on a real
instance for external adapters; changelog updated.

**Honest baseline note:** the Discord adapter, SQLite, and Docker flow have never been run in a real
environment; M0 requires that before adding features.

---

## 15. Roadmap and exit criteria

| Milestone | Scope | Exit criteria |
|---|---|---|
| **M0 — Validation and naming** *(new, first)* | Rename to Heed (MIG-1..3); `make tidy && make check && make integration`; run `docs/first-run.md` on a real Discord server; validate a real Brone export (title suffixes such as "is due", `Course` from `CATEGORIES`, time zone); license decision (D-1) | All tests green including integration; a real instance sends real reminders; Brone format findings documented and the parser adjusted; `LICENSE` present |
| **M1 — Foundation** ✅ | Config, SQLite, Discord bot, guard, Docker, CI | (baseline) |
| **M2 — Brone + reminders** ✅ | iCal, reminder engine, buttons | (baseline; validated in M0) |
| **M3 — Brief and settings** | Morning brief, `/pengaturan`, `/sinkron`, `/brief`, `/bantuan`, `sync_runs`, sync failure alerts (FR-OPS-01), deadline change detection (FR-BRONE-08). `/todo` (S) may follow M3 | US-05, US-06, US-12 pass; DB settings override the environment; ADR 0008 complete |
| **M4 — Calendar: auth + read + create** | Headless OAuth, `/kalender daftar`, `/kalender tambah` with confirmation | Events created from Discord appear in Google; token survives > 7 days (Production consent) |
| **M5 — Calendar: edit/delete, multiple calendars, sync** | Full CRUD, aliases, `accessRole`, incremental sync, event reminders | Recurring events handled; read-only calendars rejected clearly |
| **M6 — Invitations and RSVP** | Aliased contacts, invitations, RSVP, two sharing models | Invite → accept → status shown end to end |
| **M7 — Moodle token and SIAM** *(conditional)* | Spikes S-1/S-2/S-3 → decision; Tier A guaranteed; B/C only if approved; `/jadwal` | ADR 0006 complete; invariants FR-SIAM-03/04 proven by tests; features disabled by default |
| **M8 — Hardening and 1.0 release** | `doctor`, `backup`, `healthcheck`, host allowlist, SBOM and signing, multi-arch, complete documentation, `SECURITY.md`, `CHANGELOG`, self-run security audit | All NFRs met or exceptions recorded; 3 non-developer users install in ≤ 30 minutes |
| **M9 — API, `/ask`, MCP** | Local webhook/API, LLM port, agent with tool tiers, optional MCP | FR-AGT-01..04 pass; prompt injection tests; write tools require confirmation |
| **M10 — Gmail and post-1.0** | Rule-based read-only Gmail; §7.12 backlog | Per §7.10 |

> **Document synchronization.** The existing `docs/roadmap.md` numbers M1–M9 without M0 and
> without Gmail; once this PRD is approved, that roadmap MUST be aligned or replaced with a link to §15.

---

## 16. Risks and mitigations

| # | Risk | Likelihood | Impact | Mitigation |
|---|---|---|---|---|
| R1 | Brone iCal export format differs from parser assumptions | Medium | High | M0: validate with a real export; fixtures; tolerant parser; regression tests |
| R2 | Brone does not offer "Export calendar" or the token is disabled | Low–Medium | High | Check in M0; fallback: Moodle web service token (if enabled) or manual import |
| R3 | SIAM uses captchas or has no API; scraping is brittle or prohibited | High | High for attendance features | Tier A as the base value; spike first; B/C features conditional and disabled by default |
| R4 | Attendance actually lives in another system (SIADO/Gapura Apps), not SIAM | Medium | High | Spike S-1 maps it; adapter behind the `Attendance` port |
| R5 | Violation of campus rules or academic ethics | Medium | High | Invariants FR-SIAM-03/04, opt-in, risk documentation, account owner only |
| R6 | Discord adapter untested with the real `discordgo` | Medium | Medium | M0 mandatory; integration tests; staging |
| R7 | Google OAuth verification policy for sensitive or restricted scopes | Medium | Medium | User-owned OAuth client (unverified Production mode, small user cap, sufficient for self-hosting); re-verify the policy at M4/M10 |
| R8 | Google refresh token expiry (Testing mode) | High if misconfigured | Medium | Documentation + `doctor` checks consent status |
| R9 | Rate limits or Discord API changes | Low | Medium | Jittered retries, pinned versions, monitor the changelog |
| R10 | Loss of the encryption key | Low | High | Prominent documentation; `doctor` reminders; key backup command |
| R11 | Low adoption or support burden on the owner | Medium | Low–Medium | Good documentation, `doctor`, issue templates, deliberately small scope |
| R12 | Others abuse an imitation hosted service that collects student tokens | Low | Medium | README states "run it yourself, never hand your token to others"; no official hosted service |
| R13 | Prompt injection in the agent phase | Medium | Medium–High | Tool tiers, confirmation, content as data (FR-AGT-02/03) |
| R14 | Name or trademark conflict (Heed) on GitHub/Docker/Discord | Low–Medium | Low | Check availability before M0 completes (D-2) |

---

## 17. Open decisions

| ID | Question | Options | Recommendation | Deadline |
|---|---|---|---|---|
| **D-1** | License | MIT / Apache-2.0 / AGPL-3.0 | MIT (broadest adoption, compatible with BSD dependencies); AGPL if the goal is to prevent closed hosted forks. The decision MUST be made before the repository goes public | M0 |
| **D-2** | Availability of the name "Heed" (GitHub, ghcr/Docker Hub, Discord application name) | — | Check and secure the name before public release | M0 |
| **D-3** | Default calendar sharing pattern | Shared calendar / invitations / both | Support both (FR-CAL-10); default follows the selected alias | M5 |
| **D-4** | SIAM credentials | None (Tier A only) / password in vault / session cookie | Decide from Spike S-1; default Tier A | M7 |
| **D-5** | Sync rule for `done` items whose deadline changes | Stay done / reopen + notify | Reopen only when the deadline moves earlier by more than X hours and the user is notified; record in ADR 0008 | M3 |
| **D-6** | Headless OAuth flow | Device flow / copy-paste code / temporary loopback | Evaluate in M4 (device flow may be restricted for Calendar scopes; prepare an alternative) | M4 |
| **D-7** | Default LLM provider for `/ask` | Hosted / local (Ollama) / pluggable | Pluggable; no default that sends data without consent | M9 |
| **D-8** | English UI support | Yes/No | Post-1.0; structure ready | Post-1.0 |

### Mandatory research spikes before implementation

| ID | Question answered | Output |
|---|---|---|
| **S-1** | Where does UB attendance actually happen (SIAM, SIADO, Gapura Apps)? Are there captchas or OTPs? Do campus rules permit automation? How does authentication work (session cookie, token)? | Findings document + ADR 0006 setting which Tier A/B/C may be built |
| **S-2** | Does Brone enable the Moodle web service (mobile token)? What data can be read (submission status, grades, announcements)? | Decision on FR-BRONE-09/10 |
| **S-3** | Is there a safe class schedule export (iCal, PDF, page) for Tier A and `/jadwal`? | Schedule data source |
| **S-4** | Real Brone calendar export format (titles, categories, time zone, all-day events, cancellations) | Fixtures + parser adjustments (M0) |

---

## 18. Legal and ethical considerations

> Not legal advice; the project owner should seek counsel when in doubt.

- **Non-affiliation.** Heed is an independent project. The names and logos of UB, SIAM, Brone, and others belong to their respective owners; Heed does not use the UB logo and does not claim official endorsement. This statement must appear in the README.
- **Terms of service.** Users are responsible for ensuring their use of Heed (especially automated SIAM access and attendance features) complies with their campus and faculty rules. The documentation must include clear warnings.
- **Academic integrity.** Heed does not complete or submit assignments and does not falsify attendance. Attendance is submitted only on the owner's confirmation for a session they actually attended (FR-SIAM-03).
- **Personal data.** Because Heed is *self-hosted*, users are the controllers of their own data; Heed collects no third-party data. Data minimization and the rights to delete and export (NFR-PRIV) are still applied as good practice in the spirit of Indonesia's Personal Data Protection Law (UU No. 27 of 2022). When Heed is used for a partner or friend, each person runs their own instance so everyone controls their own data.
- **Platform policies.** Comply with the Discord and Google Terms of Service (API user data policies, OAuth limits). No API abuse, mass scraping, or excessive polling.
- **Dependency licenses.** Ensure compatibility (discordgo and `modernc.org/sqlite` are BSD-style licensed); record them in a `NOTICE` or third-party list before release.

---

## 19. Appendices

### Appendix A — Environment variables (reference)

| Variable | Required | Default | Notes |
|---|---|---|---|
| `HEED_ENCRYPTION_KEY` | Yes | — | Base64 AES-256 key; generate with `heed keygen` |
| `HEED_DISCORD_TOKEN` | Yes | — | Bot token |
| `HEED_DISCORD_CHANNEL_ID` | Yes | — | The only channel served |
| `HEED_DISCORD_OWNER_ID` | Recommended | — | When set: only the owner is served + reminder mentions |
| `HEED_DISCORD_GUILD_ID` | Recommended | — | Per-guild command registration (immediate) |
| `HEED_TIMEZONE` | No | `Asia/Jakarta` | IANA time zone |
| `HEED_REMINDER_OFFSETS` | No | `3d,1d,3h` | Units `d`, `h`, `m` |
| `HEED_QUIET_HOURS` | No | `23:00-06:00` | `off` to disable |
| `HEED_QUIET_URGENT_WITHIN` | No | `2h` | Closer deadlines are still reminded |
| `HEED_SYNC_INTERVAL` | No | `20m` | Minimum `5m` |
| `HEED_REMINDER_INTERVAL` | No | `1m` | Reminder evaluation frequency |
| `HEED_LOG_LEVEL` | No | `info` | |
| `HEED_LOG_FORMAT` | No | `text` | `text` or `json` |
| `HEED_DATA_DIR` | No | `./data` (`/data` in Docker) | DB location |
| `HEED_BRONE_ICAL_URL` | No | — | Fallback; `heed secret set brone_ical_url` is safer |

Planned new variables: `HEED_BRIEF_TIME`, `HEED_BRONE_HOST_ALLOWLIST`, `HEED_FAILURE_NOTIFY_AFTER`,
`HEED_GOOGLE_*` (M4), `HEED_API_ADDR`/`HEED_API_TOKEN` (M9), `HEED_LLM_*` (M9).

### Appendix B — CLI commands

| Command | Function | Status |
|---|---|---|
| `heed serve` | Run the bot + scheduler | ✅ |
| `heed sync [--check]` | Sync once | ✅ |
| `heed secret set\|list\|delete <name>` | Manage secrets (value from stdin) | ✅ |
| `heed keygen` | Generate an encryption key | ✅ |
| `heed version` | Version | ✅ |
| `heed doctor` | Diagnostics | ⬜ M8 |
| `heed backup <file>` | DB backup | ⬜ M8 |
| `heed healthcheck` | For Docker HEALTHCHECK | ⬜ M8 |
| `heed export` / `heed purge` | Export / delete data | ⬜ M8 |
| `heed secret rekey` | Key rotation | ⬜ (Could) |

### Appendix C — Example reminder card (UX reference)

The card text is user-facing and therefore Indonesian (NFR-I18N-01).

```
⏰  Laporan Praktikum 3 — tenggat 2 hari lagi
Mata Kuliah : Basis Data
Tenggat     : Jumat, 22 Nov 2026 23:59 WIB  (dalam 2 hari 5 jam)
Tautan      : (Brone)
[ ✅ Selesai ] [ ⏰ Tunda 1 jam ] [ ⏰ Tunda 3 jam ] [ 🙈 Abaikan ]
```

The card color follows urgency (for example neutral → yellow → red). The text never contains tokens
or secret-bearing URLs (the Brone link is the assignment page URL, not the export URL).

### Appendix D — Glossary

| Term | Meaning |
|---|---|
| **Brone** | UB's Moodle-based e-learning platform (brone.ub.ac.id) |
| **SIAM** | UB's Student Academic Information System (siam.ub.ac.id) |
| **Presensi** | Class attendance |
| **iCal / ICS** | RFC 5545 calendar format |
| **Offset** | Time before a deadline at which a reminder is sent |
| **Quiet hours** | Time window during which reminders are deferred |
| **Snooze** | Postponing a reminder until a given time |
| **Instance** | One complete Heed process (bot, DB, key) owned by one person |
| **Port / Adapter** | Core interface / its implementation for an external system |
| **Vault** | Encrypted secret storage in the DB |
| **ADR** | Architecture Decision Record |
| **Tool tier** | Agent tool permission level (read / write-with-confirmation / forbidden) |
| **MCP** | Model Context Protocol, a standard for exposing tools to AI agents |

### Appendix E — Revision history

| Version | Date | Changes |
|---|---|---|
| 0.1 | 2026-11-20 | Initial draft: consolidated M1–M2 design decisions, Heed naming, M0–M10 plan |
