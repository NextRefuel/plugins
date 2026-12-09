---
description: Welcome to NextRefuel and get the code to connect your phone
argument-hint: "[new]"
allowed-tools: Bash(sh "${CLAUDE_PLUGIN_ROOT}/run.sh" init claude:*)
disable-model-invocation: true
model: haiku
---
<output>
!`sh "${CLAUDE_PLUGIN_ROOT}/run.sh" init claude $ARGUMENTS 2>&1`
</output>

Reply only with the content between <output> and </output>, copied exactly as it is: the code block with the drawing, character by character, then the Markdown text after it. Do not add anything before or after it, and do not translate it: it is already in the user's language. This reply already delivers the connection code, or says that this computer is already connected and no code is needed: if the NextRefuel plugin also asked you to pass on its connection-code line ("NextRefuel: ..."), do not repeat it. If the content is a shell error, say in one sentence, in the same language as the user, that the code could not be created right now and suggest running `/nextrefuel:init` again in a moment.
