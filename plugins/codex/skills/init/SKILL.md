---
name: init
description: Welcome to NextRefuel and get the code to connect your phone. Use only when the user invokes it explicitly.
---
The NextRefuel plugin has already shown the user its welcome screen, right above this message. It shows either a connection code or that this computer is already connected.

Reply with one short sentence, in the user's language. If the screen shows a code, ask them to enter it in the NextRefuel app on their phone. If it says the computer is already connected, say that no code is needed. Do not repeat the code, do not run any command and do not add anything else.

If no welcome screen was shown (the plugin hooks may not be trusted yet), tell the user in one sentence to type `/hooks`, trust the NextRefuel hooks and run `$nextrefuel:init` again.
