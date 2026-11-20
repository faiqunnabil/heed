# Architecture

Heed follows a **hexagonal** (ports and adapters) architecture with one governing rule:
**dependencies point inward only.** The core has no knowledge of Discord, SQL, or HTTP.

```mermaid
flowchart LR
  subgraph Adapters[Adapters - outside world]
    D[adapters/discord]
    B[source/brone]
    S[store/sqlite]
    M[store/memory]
  end
  subgraph Core[Core]
    APP[app<br/>Syncer, Reminders, Tasks, Health]
    R[reminder<br/>pure engine]
    P[ports<br/>interfaces]
    DOM[domain]
  end
  CMD[cmd/heed<br/>composition root]

  CMD --> D & B & S & APP
  D --> APP
  D --> PR[present]
  APP --> P
  APP --> R
  B -.implements.-> P
  S -.implements.-> P
  M -.implements.-> P
  R --> DOM
  P --> DOM
  PR --> R
```

## Package map

| Package | Responsibility | External dependencies |
|---|---|---|
| `domain` | Business types: `Item`, `Status`, `Source` | None |
| `reminder` | **Pure reminder engine**: data in, decisions out | None |
| `ports` | Interfaces to the outside world: `Source`, `ItemRepository`, `ReminderLog`, `Notifier` | None |
| `app` | Use cases: `Syncer`, `Reminders`, `Tasks`, `Health` | None |
| `present` | Indonesian text formatting (durations, deadlines, lists) with no Discord types | None |
| `config` | Environment configuration, validated in a single pass | None |
| `secrets` | AES-256-GCM encryption and the `Vault` | None |
| `ical` | iCalendar parser for the subset Moodle emits | None |
| `scheduler` | Periodic jobs with jitter and error and panic recovery | None |
| `source/brone` | Adapter: Moodle calendar export URL to `domain.Item` | None |
| `store/sqlite` | Adapter: SQLite through `database/sql` with embedded migrations | `modernc.org/sqlite` driver (linked in `cmd`) |
| `store/memory` | Adapter for tests | None |
| `adapters/discord` | Adapter: slash commands, buttons, notifications | `discordgo` |
| `cmd/heed` | Composition root and CLI | — |

Only two packages touch third-party libraries, and both are adapters. Replacing Discord with
another chat platform means writing one adapter that satisfies `ports.Notifier` and calls
`app.Tasks`; the core stays unchanged.

## Primary flows

**Synchronization** (`app.Syncer`, every ~20 minutes with jitter)

1. `Source.Fetch` retrieves a full snapshot from Brone.
2. `planSync`, a pure function, diffs it against the database into a `ChangeSet`.
3. `ItemRepository.Apply` commits it in a single transaction.

Reconciliation rules: new items are stored; changed items are updated; **a changed deadline re-arms
its reminders**; open items missing from a *non-empty* feed are marked `removed`; an empty feed is
never interpreted as "every task was deleted"; items the user marked done or dismissed are left
untouched.

**Reminders** (`app.Reminders.Tick`, every minute)

1. Load open items and the history of delivered reminders.
2. `reminder.Evaluate` decides what is due (see the rules below).
3. For each decision: **record, send, roll back on failure.** A Discord failure is retried on the
   next tick; a database failure never causes a reminder to be delivered repeatedly.

**Buttons**: `Bot.handleComponent` calls `app.Tasks` (`Complete`, `Dismiss`, `Snooze`), then updates
the original message and removes its buttons so the action cannot be applied twice.

## Reminder engine rules

- Only `open` items that are not overdue and not snoozed are considered.
- Each offset (for example 3d, 1d, 3h) fires at most once per item.
- When several offsets elapse at once (the bot was offline or the item was discovered late),
  **only one** message is sent, for the most urgent offset, and all of them are marked handled.
- Quiet hours defer reminders unless the deadline is closer than `HEED_QUIET_URGENT_WITHIN`.
  Deferred reminders are never dropped.
- An expired snooze produces a "snooze ended" message when nothing else is due.
- A snooze never extends past the deadline; it is clamped to the deadline minus 5 minutes.

## Testing strategy

| Layer | Approach |
|---|---|
| `reminder`, `present`, `config`, `secrets` | Table-driven unit tests with no I/O |
| `ical`, `source/brone` | Synthetic fixtures and TLS `httptest`, including a test that **tokens never leak** into errors |
| `app` | `store/memory` with fake sources and notifiers and `clock.Fake` |
| `store/sqlite` | Integration tests behind the `integration` build tag, using the real driver in CI |
| `adapters/discord` | Pure parts: authorization, custom IDs, command definitions |

## Extension points

- **New data sources** (SIAM, Google Calendar): implement `ports.Source`, or a new interface when
  the data shape differs, and register it in `cmd/heed/runtime.go`.
- **New chat platforms**: a new adapter that calls `app.Tasks` and satisfies `ports.Notifier`.
- **The `/ask` agent**: see [agent.md](agent.md). The use cases in `app` are already the single
  entry point.
- **External integrations such as n8n**: see [ADR 0003](adr/0003-go-core-n8n-optional.md).
