package run

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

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

// initCommand é como cada CLI chama as boas-vindas: comando no Claude Code, skill no
// Antigravity (/plugin:skill) e no Codex ($plugin:skill).
var initCommand = map[string]string{"claude": "/nextrefuel:init", "gemini": "/nextrefuel:init", "codex": "$nextrefuel:init"}

// welcomeCommand diz se o texto digitado é o comando de boas-vindas daquela CLI.
func welcomeCommand(provider, prompt string) bool {
	f := strings.Fields(prompt)
	return len(f) > 0 && f[0] == initCommand[provider]
}

type welcomeInfo struct {
	provider, code string
	expires        time.Time
	pt             bool
}

func loadWelcome(provider string) (welcomeInfo, error) {
	if products[provider] == "" {
		provider = "claude"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	code, expires, err := ensureCode(ctx, false)
	if err != nil {
		store.Log("boas-vindas: %v", err)
	}
	return welcomeInfo{provider, code, expires, portuguese()}, err
}

// Welcome atende o /nextrefuel:init. No terminal o gancho já mostrou as boas-vindas em
// cores; aqui sai só a linha que a CLI repete. Fora do terminal sai o texto completo em
// Markdown.
func Welcome(provider string, stdout io.Writer) error {
	w, err := loadWelcome(provider)
	switch {
	case err != nil:
		fmt.Fprint(stdout, map[bool]string{
			true:  "**NextRefuel:** não foi possível gerar o código de conexão agora. Tente de novo em instantes.\n",
			false: "**NextRefuel:** could not create the connection code right now. Please try again in a moment.\n",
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
	for i, row := range logo {
		b.WriteString(paint(row))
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
		line = strings.Replace(line, w.code, code(w.code), 1)
		text[i] = strings.Replace(line, initCommand[w.provider], code(initCommand[w.provider]), 1)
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
