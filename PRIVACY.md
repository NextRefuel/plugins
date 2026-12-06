# NextRefuel privacy policy

Last updated: December 6, 2026

NextRefuel shows, on your phone, how much of your AI CLI quotas you have used (Claude Code, Codex and Antigravity). This policy covers the NextRefuel plugins in this repository, the NextRefuel server and the NextRefuel phone app.

## What the plugins collect

The plugins run on your computer and send the NextRefuel server only the fields listed in [`contracts/report-v2.schema.json`](contracts/report-v2.schema.json). Any other field makes the server refuse the report. Those fields are:

- for each quota limit: its name (for example "weekly"), the percentage used, the time until it resets and the window length;
- your plan type, when the CLI reports it (for example "pro");
- the plugin version, the CLI name and version, and the operating system family (Windows, macOS or Linux);
- for Claude Code only, and only if you turn on the "token totals" option: the number of tokens used per day over the last 7 days. With this option on, the plugin reads the token counters stored in Claude Code's local session logs. It never reads or sends the text of your conversations.

The plugins never send your conversations, prompts, answers, files, file names, project names, credentials or the e-mail address of your AI accounts.

## What the server stores

- **Usage data:** the latest report from each of your computers and the combined view your phone shows.
- **Connections:** for each computer and each phone, a SHA-256 hash of its access key (the keys themselves are never stored), when it was connected and when it was last active.
- **Phone name:** the device name your phone reports when you connect it (for example "POCO X3 Pro"), so you can tell your phones apart.
- **Phone identifier:** a one-way hash of an identifier that Android gives the NextRefuel app on your phone. It is used only to recognize the same phone when it connects again (for example after reinstalling the app), so the old connection is removed instead of the phone appearing twice. It cannot be used to identify your phone in other apps.
- **Notifications:** your phone's Firebase Cloud Messaging token, used only to send you usage notifications, and a log of the notifications sent (time, provider and delivery result).
- **Connection codes:** the 8-character code used to connect a phone, deleted when used or after 10 minutes.

There is no sign-up: NextRefuel does not ask for your name, e-mail address or phone number. Your account is identified only by the keys stored on your computers and phones.

## How the data is used

Only to show your usage on your phone and to send you notifications about it. NextRefuel does not sell data, show ads or build profiles, and does not share data with third parties except the service providers below.

## Service providers

- **Cloudflare** hosts the server and its database. Like any web host, it processes your IP address to deliver requests; NextRefuel uses it only for rate limiting and does not store it.
- **Google Firebase Cloud Messaging** delivers the notifications to your phone.
- **GitHub** hosts the plugins and the core program that the plugins download on first use.

## Retention and deletion

Data is kept while your account exists. To delete your account and all its data, open the NextRefuel app and tap **Delete account** at the end of the home screen. Deletion is immediate and permanent. Uninstalling a plugin stops new data from being sent from that computer.

## Data on your computer

The plugins keep their state in `~/.nextrefuel` on your computer. The computer's access key is protected by the operating system (DPAPI on Windows, Keychain on macOS, libsecret on Linux, or a file only your user can read).

## Children

NextRefuel is not intended for people under 18.

## Changes

Changes to this policy are published in this repository, with the date at the top.

## Contact

Questions, requests and security reports: [open an issue](https://github.com/NextRefuel/plugins/issues) in this repository.
