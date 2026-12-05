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

## Security and privacy

### How the binaries are built and how to verify them

Each plugin runs `nextrefuel-core`, a small program built from the Go source in `core/`. The CLIs install plugins by copying this repository, so the ready-built programs for Windows, macOS and Linux (Intel/AMD and ARM) are kept in `plugins/*/bin/`. Nothing is downloaded when the plugin runs.

The build is reproducible: the same source and the same Go version always produce the same bytes, on any computer. `build.sh` uses the Go version in `go.mod` and builds with `CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags "-s -w -buildid="`.

You can check the binaries in three ways:

- **Automatic check on every change.** On every push and pull request to `main`, GitHub Actions ([`.github/workflows/build.yml`](.github/workflows/build.yml)) runs the tests, rebuilds all binaries from source and fails if any byte differs from the binaries in the repository.
- **Checksums.** `SHA256SUMS` lists the SHA-256 hash of every binary in the repository. From a copy of the repository, run `sha256sum -c SHA256SUMS` (on macOS: `shasum -a 256 -c SHA256SUMS`). To rebuild them yourself, install the Go version named in `go.mod`, run `sh build.sh` and check that `git status` shows no changes.
- **Release attestations.** Each version tag gets a GitHub Release with the 6 binaries, a `SHA256SUMS` file and a build provenance attestation signed by GitHub Actions, which links each binary to the commit and workflow that built it. Check a release file, or the binary installed with the plugin (it is the same file), with the [GitHub CLI](https://cli.github.com/):

  ```
  gh attestation verify nextrefuel-core-linux-amd64 --repo NextRefuel/plugins
  gh attestation verify plugins/claude/bin/linux-amd64/nextrefuel-core --repo NextRefuel/plugins
  ```

### What the hooks do

The hooks call `run.sh` (or `run.cmd` on Windows), which only picks the binary for your system and runs it. If there is no binary for your system, it exits without doing anything. A hook never blocks the CLI: it returns right away and any reading of usage happens in a separate background process.

**Claude Code** ([`plugins/claude/hooks/hooks.json`](plugins/claude/hooks/hooks.json)):

- **SessionStart**: starts a background read of your usage. While no phone is connected to this computer, it also gets a connection code from the NextRefuel server (the first time, this registers the computer with the server) and returns two things: the connection-code message, shown in the terminal, and one line of context for the assistant asking it to show that same message to you. The line of context is exactly: *"The NextRefuel plugin is waiting for a phone to connect. In your first reply of this session, pass the following line on to the user, on its own line and unchanged:"* followed by the plugin's own message (for example *"NextRefuel: to follow your Claude usage on your phone, open the NextRefuel app and enter the code ... The code is valid until ..."*). It only relays that message; it asks for nothing else. Once a phone is connected, the hook adds nothing to the session (the message comes back only if every phone is later disconnected). If the server cannot be reached, the hook waits at most 4 seconds, adds nothing and does not try again for 15 minutes.
- **UserPromptSubmit**: does nothing unless the prompt starts with `/nextrefuel:init`. In that case, in the terminal, it shows the welcome screen with the connection code (getting one from the server if needed). The prompt is only compared with that command; it is not stored or sent.
- **Stop**: starts a background read of your usage after each reply.

**Codex** ([`plugins/codex/hooks/hooks.json`](plugins/codex/hooks/hooks.json)): the same three events with the same behavior. The welcome screen appears when the prompt starts with `$nextrefuel:init`.

**Antigravity** ([`plugins/antigravity/hooks.json`](plugins/antigravity/hooks.json)):

- **SessionStart**: the same as in Claude Code. Antigravity does not show hook messages to the user, so the connection-code line is added to the conversation as a system message for the assistant to pass on.
- **PreInvocation**: does nothing unless your message starts with `/nextrefuel:init`. In that case it shows the welcome screen with the connection code and ends the turn without calling the model, so it uses no quota.
- **Stop**: starts a background read of your usage after each reply.

### How usage is read

Reads start only after this computer has been registered with the NextRefuel server (when the first connection code is created), and run at most once every 2 minutes for each CLI.

- **Claude Code**: the plugin runs `claude -p /usage --output-format json --no-session-persistence --max-turns 1 --tools ""` in the background, in the system's temporary folder. `/usage` is a local Claude Code command: it does not call the model and uses no quota. The background session runs without the `CLAUDE*` and `ANTHROPIC*` environment variables of your current session (except `CLAUDE_CONFIG_DIR`) and has a 20-second limit. The plugin checks the answer: if it shows that the model answered (any conversation turn or any cost), the answer is discarded and Claude Code readings are paused for 24 hours. Daily token totals come from the token counters in the session logs under `~/.claude/projects/` (last 7 days); only the numbers are read.
- **Codex**: the plugin reads the latest usage-limit record that Codex itself writes in its session logs under `~/.codex/sessions/`. It does not start Codex or call any service, and only lines with that record are decoded.
- **Antigravity**: the plugin runs `agy -p /usage --output-format json` in the background, with the same check: if the model answered, the answer is discarded and readings are paused for 24 hours.

### What is stored on your computer

Everything is in `~/.nextrefuel/`. On macOS and Linux its folders and files are created readable only by you (permissions 0700 and 0600). It contains:

- `machine.json`: the connection state (server address, when the computer was connected, how many phones are connected, the open connection code).
- `state/`: for each CLI, when it was last read and sent, the last values sent, the CLI program that answered and the last error.
- `log/core.log`: a short log of reads and sends (at most 5 files of 256 KB). It never contains the token, conversations or project paths.
- The computer's access token, which is kept in the system's secure storage: encrypted with DPAPI on Windows (it only works for your user account on this computer), in the Keychain on macOS, and in libsecret on Linux. On Linux without `secret-tool`, it is kept in a file readable only by you (permissions 0600).

### What is sent

The plugin only talks to the NextRefuel server. Each report contains only the fields listed in [`contracts/report-v2.schema.json`](contracts/report-v2.schema.json): the percentage used and the reset time of each limit, the length of each limit window, the plan name (Codex only), daily token totals (Claude Code only), a sequence number, how old the reading is, and the plugin version, CLI name and version, and operating system. The plugin checks every report against this list before sending it, and the server rejects reports with any other field. The plugin also asks the server for connection codes and for the list of connected phones (`/nextrefuel:devices`).

To see exactly what would be sent, run `nextrefuel-core show <claude|codex|gemini>` from the plugin's `bin/` folder. `nextrefuel-core status` shows the connection and the last reports, and `nextrefuel-core disconnect` removes this computer from your account and deletes the local connection.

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
| `.github/workflows/build.yml` | Tests, reproducibility check and releases |
| `SHA256SUMS` | SHA-256 hash of every binary in `plugins/*/bin/` |

## Development

```
go test ./...
./build.sh                 # all 6 targets, or ./build.sh windows/amd64
```

`build.sh` also rewrites `SHA256SUMS`. Commit the binaries and `SHA256SUMS` together: the CI check fails if they do not match a rebuild from source. To publish a release, push a tag named after the core version (`v` + `Version` in `core/internal/run/run.go`, for example `v0.3.5`).

Test variables: `NEXTREFUEL_SERVER` points the core at another server.
