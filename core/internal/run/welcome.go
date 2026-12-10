package run

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"nextrefuel.dev/plugins/core/internal/server"
	"nextrefuel.dev/plugins/core/internal/store"
)

// logo é o tanque do NextRefuel em pontos (contorno e tampa em ●, combustível em •),
// gerado a partir do logo.svg dos plugins. Todas as linhas têm a mesma largura, para o
// texto ao lado ficar alinhado.
var logo = []string{
	"     ●●●●●●     ",
	" ●●●●●●●●●●●●●● ",
	"●●            ●●",
	"●●  ●●●●      ●●",
	"●●            ●●",
	"●●  ••••••••  ●●",
	"●●  ••••••••  ●●",
	"●●  ••••••••  ●●",
	"●●            ●●",
	" ●●●●●●●●●●●●●● ",
}

var products = map[string]string{"claude": "Claude Code", "gemini": "Antigravity", "codex": "Codex"}

// brandRGB são as cores dos provedores, as mesmas do app.
var brandRGB = map[string][3]int{"claude": {0xD9, 0x77, 0x57}, "gemini": {0x6B, 0x8C, 0xFF}, "codex": {0x10, 0xA3, 0x7F}}

// terminal diz se a CLI roda no terminal, onde as mensagens dos ganchos aparecem com cor. O
// app de desktop do Claude não mostra essas mensagens: lá o texto vai pela resposta.
func terminal() bool { return os.Getenv("CLAUDE_CODE_ENTRYPOINT") == "cli" }

// desktop diz se a CLI roda no app de desktop do Claude.
func desktop() bool { return os.Getenv("CLAUDE_CODE_ENTRYPOINT") == "claude-desktop" }

// scripted diz se o Claude Code foi chamado por um programa (claude -p, SDK): não há quem
// leia um aviso, e o texto poderia parar na saída de outra ferramenta.
func scripted() bool { return strings.HasPrefix(os.Getenv("CLAUDE_CODE_ENTRYPOINT"), "sdk") }

// initCommand é como cada CLI chama as boas-vindas: comando no Claude Code, skill no
// Antigravity (/plugin:skill) e no Codex ($plugin:skill).
var initCommand = map[string]string{"claude": "/nextrefuel:init", "gemini": "/nextrefuel:init", "codex": "$nextrefuel:init"}

// welcomeCommand diz se o texto digitado é o comando de boas-vindas daquela CLI.
func welcomeCommand(provider, prompt string) bool {
	f := strings.Fields(prompt)
	return len(f) > 0 && f[0] == initCommand[provider]
}

// anotherPhone diz se o comando pediu código para mais um celular ("/nextrefuel:init novo").
func anotherPhone(prompt string) bool {
	f := strings.Fields(prompt)
	return len(f) > 1 && AnotherWord(f[1])
}

// AnotherWord diz se a palavra depois do init pede código para mais um celular.
func AnotherWord(word string) bool {
	switch strings.ToLower(word) {
	case "novo", "new", "outro", "another":
		return true
	}
	return false
}

type welcomeInfo struct {
	provider, code string
	expires        time.Time
	pt             bool
	// Celulares já conectados a este computador: no lugar do código, a tela diz que já
	// está conectado, por quê, e quem vê o uso. others: os outros produtos que já enviam
	// daqui (o motivo de não precisar de código).
	phones []server.Phone
	others []string
	// latest: a versão mais nova do plugin, se esta já não for a mais nova.
	latest string
}

func loadWelcome(provider string, another bool, timeout time.Duration) (welcomeInfo, error) {
	if products[provider] == "" {
		provider = "claude"
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	w := welcomeInfo{provider: provider, pt: portuguese(), latest: newVersion()}
	// Já conectado: não gera código. Um código na tela, com o uso já chegando ao celular,
	// passava a impressão de que qualquer um conectava sem código.
	if phones := connectedPhones(ctx); len(phones) > 0 && !another {
		w.phones, w.others = phones, sendingProducts(provider)
		return w, nil
	}
	var err error
	w.code, w.expires, err = ensureCode(ctx, false)
	if err != nil {
		store.Log("boas-vindas: %v", err)
	}
	return w, err
}

// connectedPhones pergunta ao servidor os celulares da conta deste computador. Sem conexão,
// sem servidor ou com a conta excluída (aí a conexão local é esquecida): nenhum.
func connectedPhones(ctx context.Context) []server.Phone {
	token, err := store.LoadSecret("token")
	if err != nil {
		return nil
	}
	m, _ := store.LoadMachine()
	phones, err := server.New(server.URL(m.Server), token, Version).Phones(ctx)
	if errors.Is(err, server.ErrUnauthorized) {
		store.Forget()
		return nil
	}
	if err != nil {
		return nil
	}
	m.Phones, m.PhonesKnown = len(phones), true
	store.SaveMachine(m)
	return phones
}

// sendingProducts são os outros produtos que já mandaram uso deste computador.
func sendingProducts(provider string) []string {
	var out []string
	for _, p := range []string{"claude", "codex", "gemini"} {
		if p != provider && !store.LoadProvider(p).LastSentAt.IsZero() {
			out = append(out, products[p])
		}
	}
	return out
}

// Welcome atende o /nextrefuel:init. No terminal o gancho já mostrou as boas-vindas em
// cores; aqui sai só a linha que a CLI repete. Fora do terminal sai o texto completo em
// Markdown.
func Welcome(provider string, another bool, stdout io.Writer) error {
	w, err := loadWelcome(provider, another, 15*time.Second)
	switch {
	case err != nil:
		fmt.Fprint(stdout, map[bool]string{
			true:  "**NextRefuel:** não foi possível gerar o código de conexão agora. Tente de novo em instantes.\n",
			false: "**NextRefuel:** could not create the connection code right now. Please try again in a moment.\n",
		}[w.pt])
	case terminal() && len(w.phones) > 0:
		fmt.Fprint(stdout, map[bool]string{
			true:  "Este computador já está conectado ao NextRefuel.\n",
			false: "This computer is already connected to NextRefuel.\n",
		}[w.pt])
	case terminal():
		fmt.Fprint(stdout, map[bool]string{
			true:  "Digite o código no app NextRefuel.\n",
			false: "Enter the code in the NextRefuel app.\n",
		}[w.pt])
	default:
		fmt.Fprint(stdout, welcomeMarkdown(w))
	}
	return nil
}

// welcomeLines é o texto das boas-vindas, linha a linha. paint pinta trechos na cor do
// provedor e bold destaca o título; no Markdown os dois só marcam.
func welcomeLines(w welcomeInfo, paint, bold func(string) string) []string {
	lines := mainLines(w, paint, bold)
	if w.latest != "" {
		lines = append(lines, "", fmt.Sprintf(map[bool]string{
			true:  "Versão nova do plugin (%s). Como atualizar: %s",
			false: "New plugin version (%s). How to update: %s",
		}[w.pt], w.latest, updatePage))
	}
	return lines
}

func mainLines(w welcomeInfo, paint, bold func(string) string) []string {
	if len(w.phones) > 0 {
		return connectedLines(w, paint, bold)
	}
	product := products[w.provider]
	at := w.expires.Local().Format("15:04")
	cmd := paint(initCommand[w.provider])
	if w.pt {
		return []string{
			bold("Boas-vindas ao NextRefuel"),
			"Acompanhe no celular o uso das suas cotas do " + product + ".",
			"",
			"1. Instale e abra o app NextRefuel.",
			"2. Toque em Configurar no " + product + ".",
			"3. Digite o código " + paint(bold(w.code)),
			"",
			"Vale até " + at + ". Se vencer, rode " + cmd + " de novo.",
		}
	}
	return []string{
		bold("Welcome to NextRefuel"),
		"Follow your " + product + " quota usage on your phone.",
		"",
		"1. Install and open the NextRefuel app.",
		"2. Tap Set up on " + product + ".",
		"3. Enter the code " + paint(bold(w.code)),
		"",
		"Valid until " + at + ". If it expires, run " + cmd + " again.",
	}
}

// welcomeContext conta ao modelo o que a tela de boas-vindas mostrou, para a resposta dele
// combinar com ela.
func welcomeContext(w welcomeInfo) string {
	if len(w.phones) > 0 {
		return "The NextRefuel plugin has just shown the user its welcome screen: this computer is already connected to a phone, so no connection code is needed."
	}
	return "The NextRefuel plugin has just shown the user its welcome screen with a connection code to enter in the NextRefuel app."
}

// maxPhonesShown: a tela cabe ao lado do logo; acima disso, "e mais N".
const maxPhonesShown = 3

// connectedLines é a tela de quando o computador já tem celular conectado: diz quem vê o
// uso, por que não precisou de código e que nenhum aparelho novo ganhou acesso.
func connectedLines(w welcomeInfo, paint, bold func(string) string) []string {
	product := products[w.provider]
	another := paint(initCommand[w.provider] + map[bool]string{true: " novo", false: " new"}[w.pt])
	// O último acesso diferencia dois celulares de mesmo nome (o mesmo modelo, ou uma
	// conexão antiga do mesmo aparelho); o usado por último vem primeiro.
	list := append([]server.Phone(nil), w.phones...)
	sort.SliceStable(list, func(i, j int) bool { return seen(list[i]).After(seen(list[j])) })
	var phones []string
	for i, p := range list {
		if i == maxPhonesShown {
			phones = append(phones, map[bool]string{
				true:  fmt.Sprintf("• e mais %d", len(list)-i),
				false: fmt.Sprintf("• and %d more", len(list)-i),
			}[w.pt])
			break
		}
		name := server.CleanName(p.Name)
		if w.pt {
			if name == "" {
				name = "Celular sem nome"
			}
			phones = append(phones, "• "+name+", "+lastSeen(p, true))
		} else {
			if name == "" {
				name = "Unnamed phone"
			}
			phones = append(phones, "• "+name+", "+lastSeen(p, false))
		}
	}
	if w.pt {
		reason := "Não foi preciso código: este computador já tinha sido conectado."
		switch len(w.others) {
		case 0:
		case 1:
			reason = "Não foi preciso código: o plugin do " + w.others[0] + " já tinha conectado este computador."
		default:
			reason = "Não foi preciso código: os plugins do " + strings.Join(w.others, " e do ") + " já tinham conectado este computador."
		}
		lines := []string{bold("Este computador já está conectado"), "O uso do " + product + " aparece no app NextRefuel destes celulares:"}
		lines = append(lines, phones...)
		return append(lines, "", reason,
			"Nenhum celular novo ganhou acesso. Para conectar outro, rode "+another+".",
			"Não reconhece algum? Desconecte-o no app NextRefuel, em Conexões.")
	}
	reason := "No code needed: this computer was already connected."
	switch len(w.others) {
	case 0:
	case 1:
		reason = "No code needed: the " + w.others[0] + " plugin had already connected this computer."
	default:
		reason = "No code needed: the " + strings.Join(w.others, " and ") + " plugins had already connected this computer."
	}
	lines := []string{bold("This computer is already connected"), "Your " + product + " usage shows in the NextRefuel app on these phones:"}
	lines = append(lines, phones...)
	return append(lines, "", reason,
		"No new phone got access. To connect another one, run "+another+".",
		"Don't recognize one? Disconnect it in the NextRefuel app, under Connections.")
}

// seen é o último acesso do celular, ou a conexão se ele ainda não acessou.
func seen(p server.Phone) time.Time {
	if p.LastSeenAt != nil {
		return *p.LastSeenAt
	}
	return p.ConnectedAt
}

// lastSeen descreve o último acesso: "último acesso hoje às 12:20", "em 05/12 às 09:10".
func lastSeen(p server.Phone, pt bool) string {
	if p.LastSeenAt == nil {
		return map[bool]string{true: "ainda sem acesso", false: "not used yet"}[pt]
	}
	t := p.LastSeenAt.Local()
	now := time.Now()
	today := t.Year() == now.Year() && t.YearDay() == now.YearDay()
	switch {
	case pt && today:
		return "último acesso hoje às " + t.Format("15:04")
	case pt:
		return "último acesso em " + t.Format("02/01") + " às " + t.Format("15:04")
	case today:
		return "last active today at " + t.Format("15:04")
	default:
		return "last active on " + t.Format("Jan 2") + " at " + t.Format("15:04")
	}
}

// welcomeANSI monta as boas-vindas para o terminal: o logo na cor do provedor e o texto ao
// lado, a partir da segunda linha.
//
// Cada CLI mostra a mensagem de um jeito. O Claude Code e o Codex escrevem o nome do gancho
// antes da primeira linha, então ela vai em branco. O Antigravity mostra como mensagem do
// usuário, com ">" antes da primeira linha: lá a primeira linha é o nome do produto, e todo
// trecho leva cor explícita (como mensagem de erro, ele voltava à cor de erro a cada linha).
func welcomeANSI(w welcomeInfo) string {
	c := brandRGB[w.provider]
	on := fmt.Sprintf("\x1b[38;2;%d;%d;%dm", c[0], c[1], c[2])
	base, first := "\x1b[39m", ""
	if w.provider == "gemini" {
		base = "\x1b[38;2;230;230;230m"
	}
	paint := func(s string) string { return on + s + base }
	bold := func(s string) string { return "\x1b[1m" + s + "\x1b[22m" }
	if w.provider == "gemini" {
		first = paint(bold("NextRefuel"))
	}
	text := welcomeLines(w, paint, bold)
	var b strings.Builder
	b.WriteString(first + "\n")
	// O texto começa na segunda linha do logo; se for mais longo que ele, continua abaixo,
	// no mesmo alinhamento.
	blank := strings.Repeat(" ", len([]rune(logo[0])))
	for i := 0; i < len(logo) || i-1 < len(text); i++ {
		if i < len(logo) {
			b.WriteString(paint(logo[i]))
		} else {
			b.WriteString(blank)
		}
		if j := i - 1; j >= 0 && j < len(text) && text[j] != "" {
			b.WriteString(base + "    " + text[j])
		}
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// welcomeMarkdown é a versão para quando as mensagens dos ganchos não aparecem: o logo
// num bloco de código e o texto em Markdown, para a CLI repassar.
func welcomeMarkdown(w welcomeInfo) string {
	code := func(s string) string { return "`" + s + "`" }
	bold := func(s string) string { return "**" + s + "**" }
	text := welcomeLines(w, func(s string) string { return s }, func(s string) string { return s })
	text[0] = bold(text[0]) + "\n" // título num parágrafo próprio
	for i, line := range text {
		// O código e o comando vão como código, o destaque que o Markdown permite.
		if w.code != "" {
			line = strings.Replace(line, w.code, code(w.code), 1)
		}
		cmd := initCommand[w.provider]
		if len(w.phones) > 0 {
			cmd += map[bool]string{true: " novo", false: " new"}[w.pt]
		}
		text[i] = strings.Replace(line, cmd, code(cmd), 1)
	}
	var b strings.Builder
	b.WriteString("```\n" + strings.Join(trimRight(logo), "\n") + "\n```\n\n")
	b.WriteString(strings.Join(text, "\n") + "\n")
	return b.String()
}

func trimRight(lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = strings.TrimRight(l, " ")
	}
	return out
}
