---
name: init
description: Welcome to NextRefuel and get the code to connect your phone. Use only when the user invokes it explicitly.
---
The NextRefuel plugin has already shown the user its welcome screen with the connection code, right above this message.

Reply with one short sentence, in the user's language, asking them to enter the code shown above in the NextRefuel app on their phone. Do not repeat the code, do not run any command and do not add anything else.

If no welcome screen was shown (the plugin hooks may not be trusted yet), tell the user in one sentence to type `/hooks`, trust the NextRefuel hooks and run `$nextrefuel:init` again.
