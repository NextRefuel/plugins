# NextRefuel for Claude Code

Follow your Claude Code quota usage on your phone. NextRefuel shows how much of your 5-hour and weekly limits you have used and when each limit refuels, in the NextRefuel phone app and its home-screen widgets, with a notification when something changes.

## Install

1. Install the NextRefuel app on your phone.
2. In Claude Code:

   ```
   /plugin marketplace add NextRefuel/plugins
   /plugin install nextrefuel@nextrefuel
   ```

3. Restart Claude Code and run `/nextrefuel:init`. It shows a welcome screen with an 8-character connection code.
4. In the app, tap **Set up** on Claude and enter the code.

Each computer is connected once. If NextRefuel's Codex or Antigravity plugin already connected this computer, no code is needed.

## Commands

- `/nextrefuel:init`: shows the welcome screen and the connection code. If a phone is already connected to this computer, it says so, lists the phones that see your usage and creates no code. To connect one more phone, run `/nextrefuel:init new`.
- `/nextrefuel:devices`: lists the phones connected to this computer, with an identifier, when each was connected and when it was last active.

## Settings

- **Send daily token totals** (off by default). When on, the plugin also sends one token total per day for the last 7 days. To calculate it, it reads only the token counters in Claude Code's local session logs (`~/.claude/projects/`), never the text of your conversations. With the option off, that folder is never opened. Change it in `/plugin` > NextRefuel > **Configure options**.

## Everything the plugin runs, sends and downloads

**Hooks** ([`hooks/hooks.json`](hooks/hooks.json)) run `run.sh` with `sh`:

- **SessionStart**: starts a background read of your usage. While no phone is connected to this computer, it gets a connection code from the NextRefuel server (the first time, this registers the computer) and returns the connection-code message for the terminal plus one line of context asking Claude to show you that same message: *"The NextRefuel plugin is waiting for a phone to connect. In your first reply of this session, pass the following line on to the user, on its own line and unchanged:"* followed by the message. It asks for nothing else, and it stops once a phone is connected. After that, the only message is the [new-version notice](https://github.com/NextRefuel/plugins#updates), at most once a day.
- **UserPromptSubmit**: does nothing unless the prompt starts with `/nextrefuel:init`; then it shows the welcome screen in the terminal. The prompt is only compared with that command; it is not stored or sent.
- **Stop**: starts a background read of your usage after each reply.

**Reading usage.** At most once every 2 minutes, in a background process, the plugin runs `claude -p /usage --output-format json --no-session-persistence --max-turns 1 --tools ""`. `/usage` is a local Claude Code command: it does not call the model and uses no quota. If the answer shows that the model replied, it is discarded and readings pause for 24 hours.

**Sending.** The plugin talks only to the NextRefuel server, `https://token-widget-server.henrique-messiasit.workers.dev`. Each report contains only the fields in [`contracts/report-v2.schema.json`](https://github.com/NextRefuel/plugins/blob/main/contracts/report-v2.schema.json): the percentage used, reset time and window length of each limit, the daily token totals if turned on, a sequence number, how old the reading is, and the plugin version, Claude Code version and operating system. The server rejects any other field. The plugin also asks the server for connection codes and for the list of connected phones. It never sends conversations, prompts, files, project names or credentials.

**Downloading the core program.** The hooks and commands run `nextrefuel-core`, a program built from the open Go source in this repository's `core/` folder. This plugin folder contains only text files. The first time it runs, `run.sh` downloads the program for your system with `curl`, over HTTPS only, from `https://github.com/NextRefuel/plugins/releases/download/v<version>/`, checks its SHA-256 hash against [`core.lock`](core.lock) and keeps it in `~/.nextrefuel/core/<version>/`. If the hash does not match, nothing runs. The build is reproducible and every release carries a GitHub build provenance attestation; see [how to verify it](https://github.com/NextRefuel/plugins#the-core-program-how-it-is-downloaded-and-how-to-verify-it).

**On your computer.** State and logs are kept in `~/.nextrefuel/`. The computer's access key is protected by the operating system (DPAPI on Windows, Keychain on macOS, libsecret on Linux, or a file only you can read).

## Troubleshooting

- **No code appears:** run `/nextrefuel:init` again. The first run needs internet access to GitHub to download the core program; if it fails, the plugin tries again a few minutes later and logs the reason in `~/.nextrefuel/log/launcher.log`.
- **The app shows no data:** check that `/nextrefuel:devices` lists your phone, then send a message in Claude Code; usage is read at most every 2 minutes.
- **Stop sending:** uninstall the plugin. To delete your account and all its data, use **Delete account** in the app.

## Support, license and privacy

- Questions and problems: [open an issue](https://github.com/NextRefuel/plugins/issues).
- [Privacy policy](https://github.com/NextRefuel/plugins/blob/main/PRIVACY.md).
- License: [MIT](LICENSE).
