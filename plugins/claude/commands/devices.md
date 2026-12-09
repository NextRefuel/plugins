---
description: Show the phones connected to NextRefuel on this computer
allowed-tools: Bash(sh "${CLAUDE_PLUGIN_ROOT}/run.sh" phones claude:*)
disable-model-invocation: true
model: haiku
---
<output>
!`sh "${CLAUDE_PLUGIN_ROOT}/run.sh" phones claude 2>&1`
</output>

Reply only with the content between <output> and </output>, copied exactly as it is, in Markdown. Do not add anything before or after it, and do not translate it: it is already in the user's language. If the NextRefuel plugin also asked you to pass on its connection-code line ("NextRefuel: ..."), add that line on its own at the end. If the content is a shell error, say in one sentence, in the same language as the user, that the phones could not be checked right now and suggest running `/nextrefuel:devices` again in a moment.
