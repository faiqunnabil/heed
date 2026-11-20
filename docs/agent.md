# Extension: the `/ask` agent

The agent can live in this repository without changes to the core. The use cases in
`internal/app` are deliberately the single entry point, so the agent is simply another inbound
adapter alongside Discord.

```
Discord /ask ─► agent (LLM loop) ─► tool registry ─► app.Tasks / app.Calendar / ...
                    │                    │
                    └─ llm.Client        └─ each tool = JSON schema + use case invocation
```

## Planned packages

| Package | Responsibility |
|---|---|
| `internal/llm` | `Client` port: send messages and tool definitions, receive text or tool calls. Implementations: Anthropic, OpenAI-compatible, Ollama. |
| `internal/agent` | Loop: send, run tools, return results, finish. Bounded by steps, tokens, and time. |
| `internal/agent/tools` | Registry. Each tool wraps one use case: `list_tasks`, `complete_task`, `snooze_task`, later `create_event`, and so on. |
| `adapters/discord` | The `/ask` handler and confirmation buttons, reusing the existing button pattern. |

Nothing in `domain`, `reminder`, or `app` needs to change. The feature is enabled through
configuration (`HEED_AGENT_ENABLED`, API key via `heed secret`) and is disabled by default.

## Safety rules

- **Three permission tiers per tool:** *read* (runs directly), *write* (always requires button
  confirmation, using the same mechanism as reminder buttons), and *forbidden* (never exposed).
- **Attendance is never an autonomous tool.** That action always originates from a button the
  owner presses.
- **External content is data, not instructions.** Task titles, descriptions, and later email
  bodies are wrapped and labeled as untrusted before entering the prompt, because they may carry
  hidden instructions (prompt injection). No tool may exfiltrate data; there is no `send_email` or
  unrestricted `http_get` tool.
- Every tool call is logged with its arguments, never with secrets.

## Scope compared with general-purpose agents

General-purpose agents offer shell access, browsing, and long-term memory. Heed's agent is
**narrow and bounded** to the academic and calendar domain, with a tool list maintained in this
repository. It is safer and easier to test, and intentionally less flexible.

## Alternative: Heed as an MCP server

Because the use cases are already typed functions, Heed can expose them as a **Model Context
Protocol** server. Users who already run an agent can then use Heed's tools without Heed shipping
its own agent. This can be delivered first, or instead of `/ask`.

## Suggested order

1. Local webhook and API (M9), which also lays the groundwork for MCP.
2. `llm.Client` and `agent` with read-only tools (`list_tasks`).
3. Write tools with confirmation.
4. Short-term conversation memory.
