# Roadmap

The [product requirements document](PRD.md#15-roadmap-and-exit-criteria) is the source of truth for
milestones and exit criteria. This page is a summary.

## Milestones

| # | Scope | Status |
|---|---|---|
| M0 | Validation and naming: rename to Heed, full test suite including integration, first run on a real Discord server, real Brone export validation, license | In progress |
| M1 | Foundation: configuration, SQLite, Discord bot, channel guard, Docker, CI | Done, pending real-world validation in M0 |
| M2 | Brone iCal, reminder engine, Done / Snooze / Dismiss buttons | Done, pending real-world validation in M0 |
| M3 | Morning brief, `/pengaturan`, `/sinkron`, `/brief`, `/bantuan`, sync history, sync failure alerts | Next |
| M4 | Google Calendar: headless OAuth, list and create events with confirmation | Planned |
| M5 | Google Calendar: edit and delete, multiple calendars, incremental sync, event reminders | Planned |
| M6 | Contacts, invitations, RSVP | Planned |
| M7 | Moodle token and SIAM schedule and attendance | Conditional on research spikes |
| M8 | Hardening and 1.0 release: `doctor`, `backup`, `healthcheck`, SBOM, multi-arch images | Planned |
| M9 | Local API, `/ask` agent, MCP | Planned, see [agent.md](agent.md) |
| M10 | Read-only Gmail and post-1.0 backlog | Planned |

## Backlog, ordered by value

1. **Personal `/todo`**: tasks outside Brone using the same reminder engine, turning the bot from a
   notifier into a productivity tool.
2. **Attendance summary and threshold alerts**: a warning before attendance drops below the
   minimum (commonly 75%; check faculty rules).
3. **Brone course updates**: new materials, lecturer announcements, quizzes opening and closing,
   grades published.
4. **Academic calendar and exams**: KRS deadlines, tuition payments, midterm and final exam
   schedules with countdowns.
5. **Study blocks and weekly summary**: automatic study slots before large deadlines and a Sunday
   evening summary.
6. **Thesis tracker**: milestones, supervision meetings, and revision reminders.
7. **Free-time finder**: "when am I free for two hours this week?" using tasks and calendar events.

## Open decisions

See [PRD §17](PRD.md#17-open-decisions).
