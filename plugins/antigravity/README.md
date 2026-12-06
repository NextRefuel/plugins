# NextRefuel for Antigravity

Follow your Antigravity quota usage on your phone, in the NextRefuel app and its widgets. Install the plugin, run `/nextrefuel:init` to get a connection code and enter it in the app. Each computer is connected once, so if another NextRefuel plugin already connected this computer, no code is needed.

The plugin contains only text files. On first use it downloads the NextRefuel core program from this repository's GitHub Release and checks its SHA-256 against `core.lock`. It sends only usage percentages and reset times to the NextRefuel server, never conversations, files or project names.

Full details on install, hooks, what is sent and how to verify the core: [README](https://github.com/NextRefuel/plugins#readme). [Privacy policy](https://github.com/NextRefuel/plugins/blob/main/PRIVACY.md). License: [MIT](LICENSE).
