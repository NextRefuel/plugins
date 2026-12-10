package run

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"nextrefuel.dev/plugins/core/internal/store"
)

// noticeEvery: o aviso de versão nova aparece no máximo uma vez por dia em cada CLI.
const noticeEvery = 24 * time.Hour

// updateCommands são os comandos que atualizam o plugin em cada CLI. No Claude Code são dois:
// sem atualizar o marketplace antes, ele responde que já está na versão mais nova.
var updateCommands = map[string][]string{
	"claude": {"claude plugin marketplace update nextrefuel", "claude plugin update nextrefuel@nextrefuel"},
	"codex":  {"codex plugin marketplace upgrade nextrefuel"},
	"gemini": {"agy plugin install https://github.com/NextRefuel/plugins/tree/main/plugins/antigravity"},
}

// updatePage explica como atualizar em cada CLI.
const updatePage = "github.com/NextRefuel/plugins#updates"

// newVersion devolve a versão mais nova dos plugins, segundo o último envio, se for mais
// nova que esta; senão, "".
func newVersion() string {
	m, _ := store.LoadMachine()
	if newer(m.PluginLatest, Version) {
		return m.PluginLatest
	}
	return ""
}

// newer diz se a versão a é mais nova que b. Uma versão fora do formato X.Y.Z nunca é.
func newer(a, b string) bool {
	x, okX := parseVersion(a)
	y, okY := parseVersion(b)
	if !okX || !okY {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

func parseVersion(v string) ([3]int, bool) {
	var out [3]int
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.ParseUint(p, 10, 16)
		if err != nil {
			return out, false
		}
		out[i] = int(n)
	}
	return out, true
}

// updateNotice é o aviso de versão nova para o começo da sessão, no máximo uma vez por dia
// em cada CLI; "" quando não há o que avisar. Não espera a rede: usa o que o último envio
// trouxe.
func updateNotice(provider string) string {
	latest := newVersion()
	if latest == "" || !store.Once("update-"+provider, noticeEvery) {
		return ""
	}
	return updateMessage(provider, latest)
}

func updateMessage(provider, latest string) string {
	pt := portuguese()
	then := map[bool]string{true: " e, em seguida, ", false: " and then "}[pt]
	commands := "`" + strings.Join(updateCommands[provider], "`"+then+"`") + "`"
	if pt {
		return fmt.Sprintf("NextRefuel: há uma versão nova do plugin (%s). Para atualizar, rode no terminal %s.", latest, commands)
	}
	return fmt.Sprintf("NextRefuel: a new version of the plugin is available (%s). To update, run %s in a terminal.", latest, commands)
}
