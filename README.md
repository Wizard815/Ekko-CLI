# ekko-cli

[![License: PolyForm Shield 1.0.0](https://img.shields.io/badge/license-PolyForm%20Shield%201.0.0-blue)](LICENSE)

Ekko Studio in a terminal: a bash-first chat agent on your own models, with
the house's apps over MCP. Go 1.24, one module, one static binary.

Full guide: [docs/ekko-cli.md](docs/ekko-cli.md). It was called Studio-cli,
then Ithaca; old settings, keys and chats carry over on the first run.

[Ekko Studio](https://github.com/Wizard815/Ekko-studio) ships it: Studio builds
a pinned commit of this repo and offers it as a chat agent. The Studio side of
that link (its plugin, routes and phone button) stays in the Studio repo, under
Studio's own license.

```bash
go build -o ~/.local/bin/ekko-cli ./cmd/ekko-cli
ekko-cli setup && ekko-cli doctor && ekko-cli
```

| Path | What |
| --- | --- |
| `cmd/ekko-cli` | flags, `setup`, `doctor`, `models`, `sessions`, `mcp`, `acp`, `-p` runs |
| `internal/llm` | OpenAI-compatible streaming client (text, thinking, tool calls, pictures) |
| `internal/tools` | bash (and background jobs), files, `view_image`, web, todo, the clean room (`box.go`) |
| `internal/agent` | the loop, the permission wall (`permission.go`), prompt, saved chats, sub-tasks, MCP tools; `v3.go` joins compaction, loop cutter, hooks, meter and the two MCP sources |
| `internal/studio` | the Studio link: list, read, ask and start chats on an Ekko Studio; Studio's MCP gateway (`gateway.go`) |
| `internal/compactor` | the digest of older turns without a model, the archive and `recall` (idea: pi-vcc) |
| `internal/loopcut` | stops a reply that repeats itself; repeated tool calls (idea: Word Salad Chopper) |
| `internal/hooks` | the user's programs in `hooks.d/<stage>/` (idea: wedow/harness) |
| `internal/meter` | the context line the model sees, `forget` (idea: freehand) |
| `internal/skills` | finding skills, packs from git, the capped prompt list |
| `examples/hooks` | three hooks to copy |
| `internal/guard` | the auditor: classifier client for incoming text, the command auditor's prompt |
| `internal/mcp` | MCP client: streamable HTTP and local commands |
| `internal/acp` | Agent Client Protocol server (for Studio and editors) |
| `internal/ui` | the chat screen and slash commands |
| `internal/config` | config file, env names, the house's servers |
| `internal/fakes` | fake model server and MCP server for tests |

Working on it: [AGENTS.md](AGENTS.md). Code from others in the binary:
[THIRD_PARTY.md](THIRD_PARTY.md).

## License

ekko-cli is source-available under the
[PolyForm Shield License 1.0.0](LICENSE). You can read, run, change and share
it for free, including at work. You can't sell it or offer it as a competing
product or hosted service without permission: open an issue titled
"License request" to ask. [docs/LICENSING.md](docs/LICENSING.md) explains it
in plain English.
