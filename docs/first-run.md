# First-run checklist

The Discord integration and the real SQLite driver can only be verified on a machine with access
to those dependencies. Run the steps in order and stop at the first failure.

## 1. Build and check

```bash
make check       # gofmt, go vet, go test -race
```

A compilation error in `internal/adapters/discord` almost always points to a small difference
between the installed `discordgo` version and the API the code expects, such as a field name or a
signature. The fix is confined to that package.

## 2. Real SQLite tests

```bash
make integration
```

This exercises migrations, the atomicity of `Apply`, the reminder log, and the `Vault` against the
real driver.

## 3. Data check without Discord

```bash
export HEED_ENCRYPTION_KEY=$(./bin/heed keygen | cut -d= -f2)
read -rs URL && printf %s "$URL" | ./bin/heed secret set brone_ical_url
./bin/heed sync --check
```

Inspect the output against **your real Brone data**, in particular:

- Is `Title` clean? Moodle usually appends a suffix such as "is due", which may differ in the
  Indonesian locale. If it is noisy, add title cleanup in `internal/source/brone` with a fixture
  taken from your real export.
- Is `Course` populated from `CATEGORIES`? If it is empty, find the field that carries the course name.
- Do the deadlines match those shown in Brone, including the time zone?

## 4. Discord checks

| Check | Expected result |
|---|---|
| Start the bot | Log line "discord ready"; `/ping`, `/status`, and `/tugas` appear in the channel |
| `/ping` from another channel | Rejected with an ephemeral "only serves channel..." message |
| `/tugas` | Task list with time remaining |
| Wait for or force a reminder (set `HEED_REMINDER_OFFSETS=30d`) | Embed with 4 buttons; you are mentioned when `HEED_DISCORD_OWNER_ID` is set |
| Press **Selesai** | Embed is dimmed, footer reads "Ditandai selesai", buttons are removed |
| Press **Tunda 1 jam** | Footer shows when the snooze ends; one hour later "Penundaan selesai" appears |
| Restart the bot | No duplicate reminder for offsets already delivered |
| Set an invalid calendar URL | `/status` shows ❌ and does **not** contain the token |

The last check matters most: confirm the token appears neither in the logs nor in `/status`.
