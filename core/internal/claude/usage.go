// Package claude lê a cota e os tokens do Claude Code na máquina, sem rede.
package claude

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // o /usage informa o fuso pelo nome; o Windows não traz a base de fusos

	"nextrefuel.dev/plugins/core/internal/report"
)

// InnerEnv marca a sessão filha aberta pelo núcleo. A sessão filha também carrega os
// plugins instalados; sem a marca, o gancho dela dispararia outra leitura.
const InnerEnv = "NEXTREFUEL_INNER"

// Uma linha do /usage, por exemplo:
//
//	Current session: 16% used · resets Dec 5, 5:49am (America/Sao_Paulo)
//	Current week (all models): 29% used · resets Dec 9, 12:59am (America/Sao_Paulo)
var limitLine = regexp.MustCompile(`(?m)^Current (session|week \(([^)]+)\)): (\d+(?:\.\d+)?)% used(?:.*?resets ([^(\n]+?)\s*(?:\(([^)\n]+)\))?\s*$)?`)

var notKey = regexp.MustCompile(`[^a-z0-9]+`)

// ErrConversation indica que o /usage virou conversa com o modelo. A resposta é
// descartada e o núcleo não tenta de novo, para não gastar cota de ninguém.
var ErrConversation = errors.New("o /usage foi respondido pelo modelo")

// ParseUsage converte o texto do /usage nas janelas do contrato. now é o momento da
// leitura; os segundos até a renovação são contados a partir dele.
func ParseUsage(text string, now time.Time) []report.Window {
	var windows []report.Window
	for _, m := range limitLine.FindAllStringSubmatch(text, -1) {
		percent, err := strconv.ParseFloat(m[3], 64)
		if err != nil || percent < 0 || percent > 100 {
			continue
		}
		w := report.Window{Percent: &percent}
		switch {
		case m[1] == "session":
			w.Key, w.WindowS = "five_hour", 5*3600
		case m[2] == "all models":
			w.Key, w.WindowS = "weekly", 7*24*3600
		default:
			slug := strings.Trim(notKey.ReplaceAllString(strings.ToLower(m[2]), "-"), "-")
			if slug == "" {
				continue
			}
			w.Key, w.WindowS = "weekly-"+slug, 7*24*3600
		}
		if len(w.Key) > 40 {
			w.Key = w.Key[:40]
		}
		if m[4] != "" {
			if reset, ok := parseReset(m[4], m[5], now); ok {
				in := int64(reset.Sub(now).Seconds())
				if in < 0 {
					in = 0
				}
				w.ResetsInS = &in
			}
		}
		windows = append(windows, w)
		if len(windows) == report.MaxWindows {
			break
		}
	}
	return windows
}

// parseReset entende "Dec 5, 5:49am", "Dec 5, 5am", "5:49am" e "5am", no fuso informado
// (ou no da máquina). Datas sem ano que ficaram para trás são do ano seguinte.
func parseReset(text, zone string, now time.Time) (time.Time, bool) {
	loc := time.Local
	if zone != "" {
		if l, err := time.LoadLocation(strings.TrimSpace(zone)); err == nil {
			loc = l
		}
	}
	local := now.In(loc)
	text = strings.Join(strings.Fields(strings.ReplaceAll(text, " at ", ", ")), " ")
	if text == "" {
		return time.Time{}, false
	}
	text = strings.ToUpper(text[:1]) + strings.ToLower(text[1:]) // "dec" e "DEC" também
	text = strings.NewReplacer("am", "AM", "pm", "PM").Replace(text)
	for _, layout := range []string{"Jan 2, 3:04PM", "Jan 2, 3PM"} {
		t, err := time.ParseInLocation("2006 "+layout, fmt.Sprintf("%d %s", local.Year(), text), loc)
		if err != nil {
			continue
		}
		if t.Before(local.AddDate(0, 0, -1)) {
			t = t.AddDate(1, 0, 0) // virada de ano
		}
		return t, true
	}
	for _, layout := range []string{"3:04PM", "3PM"} {
		clock, err := time.ParseInLocation(layout, text, loc)
		if err != nil {
			continue
		}
		t := time.Date(local.Year(), local.Month(), local.Day(), clock.Hour(), clock.Minute(), 0, 0, loc)
		if t.Before(local.Add(-5 * time.Minute)) {
			t = t.AddDate(0, 0, 1)
		}
		return t, true
	}
	return time.Time{}, false
}

// usageAnswer é a parte da saída JSON do `claude -p /usage` que interessa.
type usageAnswer struct {
	Result   string  `json:"result"`
	NumTurns int     `json:"num_turns"`
	Cost     float64 `json:"total_cost_usd"`
	Local    string  `json:"local_command"`
	IsError  bool    `json:"is_error"`
}

// DecodeUsage confere que a resposta veio do comando local, sem modelo, e devolve o texto.
func DecodeUsage(out []byte) (string, error) {
	var a usageAnswer
	if err := json.Unmarshal(bytes.TrimSpace(out), &a); err != nil {
		return "", fmt.Errorf("saída do /usage ilegível: %w", err)
	}
	if a.NumTurns > 0 || a.Cost > 0 {
		return "", ErrConversation
	}
	if a.IsError {
		return "", errors.New("o /usage respondeu com erro")
	}
	return a.Result, nil
}

// Binaries devolve os `claude` a tentar, em ordem: o que está rodando a sessão, os do
// app de desktop (do mais novo para o mais antigo) e o do PATH. Versões antigas
// respondem ao /usage sem os percentuais, por isso há mais de um.
func Binaries() []string {
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		if p == "" {
			return
		}
		key := strings.ToLower(filepath.Clean(p))
		if seen[key] {
			return
		}
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			seen[key] = true
			out = append(out, p)
		}
	}
	add(os.Getenv("CLAUDE_CODE_EXECPATH"))
	var bundled []string
	for _, v := range []string{"LOCALAPPDATA", "APPDATA"} {
		base := os.Getenv(v)
		if base == "" {
			continue
		}
		for _, pattern := range []string{"Claude*/claude-code/*/*/claude.exe", "Claude*/*/claude-code/*/*/claude.exe", "Claude*/claude-code/*/claude.exe"} {
			found, _ := filepath.Glob(filepath.Join(base, pattern))
			bundled = append(bundled, found...)
		}
	}
	sort.SliceStable(bundled, func(i, j int) bool { return newer(versionOf(bundled[i]), versionOf(bundled[j])) })
	for _, b := range bundled {
		add(b)
	}
	if p, err := exec.LookPath("claude"); err == nil {
		add(p)
	}
	return out
}

var versionPart = regexp.MustCompile(`^\d+(\.\d+)+$`)

func versionOf(path string) []int {
	parts := strings.Split(filepath.ToSlash(path), "/")
	for i := len(parts) - 1; i >= 0; i-- {
		if versionPart.MatchString(parts[i]) {
			var v []int
			for _, n := range strings.Split(parts[i], ".") {
				x, _ := strconv.Atoi(n)
				v = append(v, x)
			}
			return v
		}
	}
	return nil
}

func newer(a, b []int) bool {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return len(a) > len(b)
}

// ChildEnv é o ambiente da sessão filha: sem as variáveis da sessão em andamento (que
// mudariam a autenticação usada) e com a marca contra recursão.
func ChildEnv(parent []string) []string {
	var env []string
	for _, kv := range parent {
		name := strings.ToUpper(strings.SplitN(kv, "=", 2)[0])
		if strings.HasPrefix(name, "CLAUDE") && name != "CLAUDE_CONFIG_DIR" || strings.HasPrefix(name, "ANTHROPIC") || name == InnerEnv {
			continue
		}
		env = append(env, kv)
	}
	return append(env, InnerEnv+"=1")
}

// ReadLimits roda `claude -p /usage` em cada binário até um responder com percentuais.
// Devolve as janelas, o caminho do binário que respondeu e o motivo da falha.
func ReadLimits(ctx context.Context, binaries []string, dir string) ([]report.Window, string, error) {
	var reasons []string
	for _, bin := range binaries {
		start := time.Now()
		cmd := exec.CommandContext(ctx, bin, "-p", "/usage", "--output-format", "json",
			"--no-session-persistence", "--max-turns", "1", "--tools", "",
			// Nada de configuração de projeto ou local: só a do usuário vale aqui.
			"--setting-sources", "user")
		cmd.Dir = dir
		cmd.Env = ChildEnv(os.Environ())
		hide(cmd)
		out, err := cmd.Output()
		if ctx.Err() != nil {
			return nil, "", fmt.Errorf("/usage demorou demais")
		}
		if err != nil && len(out) == 0 {
			reasons = append(reasons, fmt.Sprintf("%s: %v", versionLabel(bin), err))
			continue
		}
		text, err := DecodeUsage(out)
		if errors.Is(err, ErrConversation) {
			return nil, bin, err
		}
		if err != nil {
			reasons = append(reasons, fmt.Sprintf("%s: %v", versionLabel(bin), err))
			continue
		}
		if windows := ParseUsage(text, start); len(windows) > 0 {
			return windows, bin, nil
		}
		reasons = append(reasons, versionLabel(bin)+": resposta sem percentuais")
	}
	if len(reasons) == 0 {
		return nil, "", errors.New("nenhum claude encontrado")
	}
	return nil, "", errors.New(strings.Join(reasons, "; "))
}

func versionLabel(bin string) string {
	if v := versionOf(bin); v != nil {
		parts := make([]string, len(v))
		for i, n := range v {
			parts[i] = strconv.Itoa(n)
		}
		return strings.Join(parts, ".")
	}
	return filepath.Base(bin)
}

// VersionOf devolve a versão do Claude Code tirada do caminho do binário, ou "".
func VersionOf(bin string) string {
	if versionOf(bin) == nil {
		return ""
	}
	return versionLabel(bin)
}
