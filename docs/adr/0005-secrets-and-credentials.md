# ADR 0005: Secrets and credentials

**Status:** Accepted

## Context

A UB password unlocks many services. A Brone calendar export token can only read one calendar and
can be revoked. Discord messages are retained by Discord and are unsuitable for carrying secrets.

## Decision

- **Use the least-privileged mechanism available.** The initial release uses the Moodle calendar
  export URL, not a password.
- **Encrypt at rest** with AES-256-GCM, using the secret name as additional authenticated data so a
  blob copied under another name fails to decrypt. The key comes only from the environment
  (`HEED_ENCRYPTION_KEY`) and is never stored in the database.
- **Secrets enter through the CLI on the server** (`heed secret set`, read from stdin), never
  through chat.
- **No leaks through errors.** Errors from `net/http` and `net/url` embed the full URL, so it is
  stripped before wrapping, and a test enforces this.
- **Stronger credentials (SIAM password, Google tokens) require a separate decision** and will use
  the same `Vault`.

## Consequences

Losing `HEED_ENCRYPTION_KEY` means every secret must be entered again. This is intentional.
