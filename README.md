# NextRefuel plugins

Follow your AI CLI quota usage on your phone. The plugin reads your usage on your computer and sends the NextRefuel app only:

- the percentage used of each limit;
- when each limit refuels;
- for Claude Code, daily token totals, only if you turn on the "Send daily token totals" option.

Conversations, files, project names and credentials never leave your computer. See [What is sent](#what-is-sent) and the [privacy policy](PRIVACY.md).

## Install

Install the NextRefuel app on your phone first, then the plugin for each CLI you use. All plugins on the same computer share one connection, so you only enter a code once.

### Claude Code

```
/plugin marketplace add NextRefuel/plugins
/plugin install nextrefuel@nextrefuel
```

Restart Claude Code and run `/nextrefuel:init` to get the connection code. Claude Code does not update plugins like this one by itself unless you [turn auto-update on](#updates). `/nextrefuel:devices` lists the phones connected to this computer.

Daily token totals are off by default. To turn them on, open `/plugin`, select NextRefuel and choose **Configure options**.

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

## Updates

When a new version is out, the plugin tells you at the start of a session, at most once a day for each CLI, and on the welcome screen. It learns the version number from the server's reply to your usage reports; it makes no extra connection. The notice is the plugin's own text with that number. In the Claude desktop app and in Antigravity, which do not show hook messages, the hook adds one line of context asking the assistant to pass the notice on to you, without running anything. The plugin never updates itself.

To update, run in a terminal and then open a new session:

- **Claude Code** (both commands, in this order; the second alone does not see new versions):

  ```
  claude plugin marketplace update nextrefuel
  claude plugin update nextrefuel@nextrefuel
  ```

  To get updates automatically, open `/plugin` in Claude Code, go to **Marketplaces**, select `nextrefuel` and turn auto-update on.

- **Codex**:

  ```
  codex plugin marketplace upgrade nextrefuel
  ```

- **Antigravity**: run the install command again; it replaces the installed version.

  ```
  agy plugin install https://github.com/NextRefuel/plugins/tree/main/plugins/antigravity
  ```

## Languages

Messages follow your system language (Portuguese or English).

## Security and privacy

### The core program: how it is downloaded and how to verify it

Each plugin runs `nextrefuel-core`, a small program built from the Go source in `core/`. The plugins themselves contain only text files. The program for your system (Windows, macOS or Linux, Intel/AMD or ARM) is downloaded the first time a plugin runs:

1. The launcher (`run.sh`, or `run.cmd` on Windows) reads `core.lock` in the plugin folder. It lists the core version and the SHA-256 hash of each of the 6 programs.
2. It downloads the program for your system with `curl`, over HTTPS only, from this repository's GitHub Release for that version: `https://github.com/NextRefuel/plugins/releases/download/v<version>/nextrefuel-core-<os>-<arch>`. No other address is used.
3. It checks the SHA-256 hash against `core.lock`. If it does not match, the file is deleted and nothing runs.
4. It keeps the verified program in `~/.nextrefuel/core/<version>/` and runs it from there on every later call, without downloading again.

If the download fails (no network, for example), the launcher exits without doing anything, writes one line to `~/.nextrefuel/log/launcher.log` and tries again later (after 5 minutes, or after 10 hook calls on Windows). A hook never waits more than about 3 seconds for the download; it carries on in the background or on the next call.

The build is reproducible: the same source and the same Go version always produce the same bytes, on any computer. `build.sh` uses the Go version in `go.mod` and builds with `CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags "-s -w -buildid="`.

You can check the program in three ways:

- **Automatic check on every change.** On every push and pull request to `main`, GitHub Actions ([`.github/workflows/build.yml`](.github/workflows/build.yml)) runs the tests, rebuilds all 6 programs from source and fails if any hash differs from `core.lock`, or if the published release for that version differs.
- **Rebuild it yourself.** Install the Go version named in `go.mod`, run `sh build.sh` and check that `git status` shows no changes: the rebuilt hashes in `core.lock` must stay the same.
- **Release attestations.** Each version has a GitHub Release with the 6 programs, a `SHA256SUMS` file and a build provenance attestation signed by GitHub Actions, which links each program to the commit and workflow that built it. Check a release file, or the program the plugin downloaded (it is the same file), with the [GitHub CLI](https://cli.github.com/):

  ```
  gh attestation verify ~/.nextrefuel/core/0.4.7/nextrefuel-core --repo NextRefuel/plugins
  ```

### What the hooks do

The hooks call `run.sh` (or `run.cmd` on Windows), which picks the program for your system, downloads it the first time as described above, and runs it. A hook never blocks the CLI: it returns right away and any reading of usage happens in a separate background process.

**Claude Code** ([`plugins/claude/hooks/hooks.json`](plugins/claude/hooks/hooks.json)):

- **SessionStart**: starts a background read of your usage. While no phone is connected to this computer, it also gets a connection code from the NextRefuel server (the first time, this registers the computer with the server) and returns two things: the connection-code message, shown in the terminal, and one line of context for the assistant asking it to show that same message to you. The line of context is exactly: *"The NextRefuel plugin is waiting for a phone to connect. In your first reply of this session, pass the following line on to the user, on its own line and unchanged:"* followed by the plugin's own message (for example *"NextRefuel: to follow your Claude usage on your phone, open the NextRefuel app and enter the code ... The code is valid until ..."*). It only relays that message; it asks for nothing else. Once a phone is connected, the hook adds nothing to the session (the message comes back only if every phone is later disconnected), except the [new-version notice](#updates). If the server cannot be reached, the hook waits at most 4 seconds, adds nothing and does not try again for 15 minutes.
- **UserPromptSubmit**: does nothing unless the prompt starts with `/nextrefuel:init`. In that case, in the terminal, it shows the welcome screen with the connection code (getting one from the server if needed). The prompt is only compared with that command; it is not stored or sent.
- **Stop**: starts a background read of your usage after each reply.

**Codex** ([`plugins/codex/hooks/hooks.json`](plugins/codex/hooks/hooks.json)): the same three events with the same behavior. The welcome screen appears when the prompt starts with `$nextrefuel:init`.

**Antigravity** ([`plugins/antigravity/hooks.json`](plugins/antigravity/hooks.json)):

- **SessionStart**: the same as in Claude Code. Antigravity does not show hook messages to the user, so the connection-code line is added to the conversation as a system message for the assistant to pass on.
- **PreInvocation**: does nothing unless your message starts with `/nextrefuel:init`. In that case it shows the welcome screen with the connection code and ends the turn without calling the model, so it uses no quota.
- **Stop**: starts a background read of your usage after each reply.

### How usage is read

Reads start only after this computer has been registered with the NextRefuel server (when the first connection code is created), and run at most once every 2 minutes for each CLI.

- **Claude Code**: the plugin runs `claude -p /usage --output-format json --no-session-persistence --max-turns 1 --tools ""` in the background, in the system's temporary folder. `/usage` is a local Claude Code command: it does not call the model and uses no quota. The background session runs without the `CLAUDE*` and `ANTHROPIC*` environment variables of your current session (except `CLAUDE_CONFIG_DIR`) and has a 20-second limit. The plugin checks the answer: if it shows that the model answered (any conversation turn or any cost), the answer is discarded and Claude Code readings are paused for 24 hours. Daily token totals are **off by default**. Only if you turn on the "Send daily token totals" option does the plugin read the token counters in Claude Code's session logs under `~/.claude/projects/` (last 7 days). It reads only the numbers, never the text of your conversations. With the option off, that folder is never opened.
- **Codex**: the plugin reads the latest usage-limit record that Codex itself writes in its session logs under `~/.codex/sessions/`. It does not start Codex or call any service, and only lines with that record are decoded.
- **Antigravity**: the plugin runs `agy -p /usage --output-format json` in the background, with the same check: if the model answered, the answer is discarded and readings are paused for 24 hours.

### What is stored on your computer

Everything is in `~/.nextrefuel/`. On macOS and Linux its folders and files are created readable only by you (permissions 0700 and 0600). It contains:

- `machine.json`: the connection state (server address, when the computer was connected, how many phones are connected, the open connection code, the newest plugin version).
- `state/`: for each CLI, when it was last read and sent, the last values sent, the CLI program that answered and the last error, and when the new-version notice was last shown.
- `settings.json`: whether Claude Code daily token totals are on.
- `core/<version>/`: the downloaded core program and a file marking that its hash was checked.
- `log/core.log`: a short log of reads and sends (at most 5 files of 256 KB). It never contains the token, conversations or project paths. `log/launcher.log` records download problems.
- The computer's access token, which is kept in the system's secure storage: encrypted with DPAPI on Windows (it only works for your user account on this computer), in the Keychain on macOS, and in libsecret on Linux. On Linux without `secret-tool`, it is kept in a file readable only by you (permissions 0600).

### What is sent

Besides the one-time download of the core program from GitHub, the plugin only talks to the NextRefuel server, `https://token-widget-server.henrique-messiasit.workers.dev`. Each report contains only the fields listed in [`contracts/report-v2.schema.json`](contracts/report-v2.schema.json): the percentage used and the reset time of each limit, the length of each limit window, the plan name (Codex only), daily token totals (Claude Code only, when turned on), a sequence number, how old the reading is, and the plugin version, CLI name and version, and operating system. The plugin checks every report against this list before sending it, and the server rejects reports with any other field. The plugin also asks the server for connection codes and for the list of connected phones (`/nextrefuel:devices`).

To see exactly what would be sent, run `nextrefuel-core show <claude|codex|gemini>` from `~/.nextrefuel/core/<version>/`. `nextrefuel-core status` shows the connection and the last reports, and `nextrefuel-core disconnect` removes this computer from your account and deletes the local connection.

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
| `plugins/*/core.lock` | Core version and SHA-256 of each released program |

## Development

```
go test ./...
./build.sh                 # all 6 targets into dist/, or ./build.sh windows/amd64
```

A full `build.sh` also rewrites every `core.lock`. Commit them with the source change: the CI check fails if they do not match a rebuild. Each core change needs a new `Version` in `core/internal/run/run.go`; a published release is never replaced. To publish, push the tag `v` + `Version` (for example `v0.4.0`) and wait for the release before pushing `main`, so users who update never find a missing release. Then set `PLUGIN_LATEST` on the server, which turns on the new-version notice.

## Support, license and privacy

- Questions and problems: [open an issue](https://github.com/NextRefuel/plugins/issues).
- License: [MIT](LICENSE). The NextRefuel name and logo are not covered by the license.
- [Privacy policy](PRIVACY.md).

Test variables: `NEXTREFUEL_SERVER` points the core at another NextRefuel server or at `localhost`; any other address is ignored.
