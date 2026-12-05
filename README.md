# NextRefuel plugins

Follow your AI CLI quota usage on your phone. The plugin reads your usage on your computer and sends the NextRefuel app only:

- the percentage used of each limit;
- when each limit refuels;
- daily token totals.

Conversations, files, project names and credentials never leave your computer. To see exactly what would be sent, run `nextrefuel-core show <claude|codex|gemini>` from the plugin's `bin/` folder.

## Install

Install the NextRefuel app on your phone first, then the plugin for each CLI you use. All plugins on the same computer share one connection, so you only enter a code once.

### Claude Code

```
/plugin marketplace add NextRefuel/plugins
/plugin install nextrefuel@nextrefuel
```

Restart Claude Code and run `/nextrefuel:init` to get the connection code. `/nextrefuel:devices` lists the phones connected to this computer.

### Codex

```
codex plugin marketplace add NextRefuel/plugins
codex plugin add nextrefuel@nextrefuel
```

Open Codex, type `/hooks` and trust the NextRefuel hooks, then run `$nextrefuel:init` to get the connection code.

### Antigravity

```
agy plugin install https://github.com/NextRefuel/plugins/tree/main/plugins/antigravity
```

Open Antigravity and run `/nextrefuel:init` to get the connection code.

Then, in the app, tap **Set up** on the provider and enter the code.

## Languages

Messages follow your system language (Portuguese or English).

## Repository layout

| Folder | Contents |
|---|---|
| `contracts/` | Schema of the report sent to the server (v2): the closed list of fields |
| `core/` | `nextrefuel-core`, in Go, shared by all plugins |
| `plugins/claude/` | Claude Code plugin |
| `plugins/codex/` | Codex plugin |
| `plugins/antigravity/` | Antigravity plugin |
| `.claude-plugin/marketplace.json` | Claude Code marketplace |
| `.agents/plugins/marketplace.json` | Codex marketplace |

## Development

```
go test ./...
./build.sh                 # all 6 targets, or ./build.sh windows/amd64
```

Test variables: `NEXTREFUEL_SERVER` points the core at another server.
