package run

import (
	"os"
	"strings"

	"nextrefuel.dev/plugins/core/internal/store"
)

// tokenTotalsEnv traz a opção token_totals do plugin do Claude Code (userConfig em
// plugin.json). O Claude Code exporta CLAUDE_PLUGIN_OPTION_<CHAVE> aos processos dos
// ganchos, com "true" ou "false", só quando o usuário gravou um valor; sem valor gravado
// a variável não existe e vale o padrão, desligado. O processo desprendido da leitura
// herda o ambiente do gancho.
const tokenTotalsEnv = "CLAUDE_PLUGIN_OPTION_TOKEN_TOTALS"

// pluginRootEnv só existe dentro de um gancho de plugin do Claude Code (e no processo
// desprendido que ele inicia).
const pluginRootEnv = "CLAUDE_PLUGIN_ROOT"

// hookTokenTotals lê a opção no ambiente do gancho. ok é falso fora de um gancho do
// Claude Code, onde o ambiente não diz nada sobre a opção.
func hookTokenTotals() (on, ok bool) {
	if v := strings.TrimSpace(os.Getenv(tokenTotalsEnv)); v != "" {
		return strings.EqualFold(v, "true") || v == "1", true
	}
	if os.Getenv(pluginRootEnv) != "" {
		return false, true // gancho do plugin sem valor gravado: o padrão, desligado
	}
	return false, false
}

// claudeTokenTotals diz se os totais diários de tokens do Claude entram no relatório. Com
// a opção desligada, os logs de sessão (~/.claude/projects) nem são abertos. Fora de um
// gancho (show, status, report rodados à mão) vale o que o último gancho gravou.
func claudeTokenTotals() bool {
	if on, ok := hookTokenTotals(); ok {
		return on
	}
	return store.LoadSettings().ClaudeTokenTotals
}

// rememberTokenTotals grava a opção vista pelo gancho do Claude Code, para os comandos
// rodados fora dele. Só escreve quando muda: o gancho roda a cada resposta.
func rememberTokenTotals() {
	on, ok := hookTokenTotals()
	if !ok {
		return
	}
	if s := store.LoadSettings(); s.ClaudeTokenTotals != on {
		s.ClaudeTokenTotals = on
		store.SaveSettings(s)
	}
}
