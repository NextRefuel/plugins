---
name: init
description: Welcome to NextRefuel and get the code to connect your phone. Use only when the user invokes it explicitly.
---
The NextRefuel plugin shows its welcome screen right above this message and tells you, in a NextRefuel context note, what the screen showed: a connection code, or that this computer is already connected.

Reply with one short sentence, in the user's language, that matches that note. If it says a code was shown, ask them to enter the code in the NextRefuel app on their phone. If it says the computer is already connected, say that no code is needed. Do not repeat the code, do not run any command and do not add anything else.

Only if there is no NextRefuel context note at all, the hooks may not be trusted yet: tell the user in one sentence that, if no NextRefuel screen appeared above, they should type `/hooks`, trust the NextRefuel hooks and run `$nextrefuel:init` again.
