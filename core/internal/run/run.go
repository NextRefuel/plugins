// Package run junta as peças: o gancho da CLI, a leitura desprendida e os comandos do
// núcleo (ADR 0003).
package run

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"nextrefuel.dev/plugins/core/internal/claude"
	"nextrefuel.dev/plugins/core/internal/codex"
	"nextrefuel.dev/plugins/core/internal/gemini"
	"nextrefuel.dev/plugins/core/internal/report"
	"nextrefuel.dev/plugins/core/internal/server"
	"nextrefuel.dev/plugins/core/internal/store"
)

// Version é a versão do núcleo e do plugin (SemVer), enviada em source.plugin.
var Version = "0.4.7"

const (
	// MinInterval é o intervalo mínimo entre leituras de um provedor (decisão de 05/12/2026).
	MinInterval  = 2 * time.Minute
	usageTimeout = 20 * time.Second
	hookNetwork  = 4 * time.Second
	// hookWelcome: a tela de boas-vindas pelo gancho segura a mensagem do usuário; passado
	// esse prazo, o comando segue e mostra a tela pelo caminho normal.
	hookWelcome = 3 * time.Second
	// retryAfter: depois de uma falha de rede ao conectar, as sessões seguintes não
	// esperam o servidor de novo antes desse tempo.
	retryAfter = 15 * time.Minute
	// codeRecheck: um código dado ou confirmado pelo servidor há menos que isso é mostrado
	// sem nova consulta (o gancho e o comando de uma mesma mensagem).
	codeRecheck = 20 * time.Second
)

// sendGap: o servidor recusa envios mais próximos que isso (429); nem vale ler.
var sendGap = 30 * time.Second

// Pontos de troca para os testes.
var (
	readLimits       = claude.ReadLimits
	binaries         = claude.Binaries
	readGeminiLimits = gemini.ReadLimits
	geminiBinaries   = gemini.Binaries
	codexSessions    = codex.SessionsDir
	logsDir          = claude.LogsDir
	spawn            = spawnReport
)

// Inner diz se este processo nasceu de uma leitura do próprio núcleo.
func Inner() bool { return os.Getenv(claude.InnerEnv) != "" }

// ---------- gancho ----------

// Hook roda dentro do gancho da CLI: lê o evento, devolve o controle na hora e deixa a
// leitura para um processo desprendido. Nunca falha de forma visível: a única saída é a
// mensagem de conexão.
func Hook(provider string, stdin io.Reader, stdout io.Writer) {
	defer func() { recover() }()
	if Inner() || provider != "claude" && provider != "gemini" && provider != "codex" {
		return
	}
	if provider == "claude" {
		rememberTokenTotals()
	}
	raw, _ := io.ReadAll(io.LimitReader(stdin, 1<<20))
	switch hookEvent(raw) {
	case "SessionStart":
		if msg := connectionMessage(provider); msg != "" {
			sessionMessage(stdout, provider, msg, "The NextRefuel plugin is waiting for a phone to connect. In your first reply of this session, pass the following line on to the user, on its own line and unchanged: "+msg)
		} else if provider != "claude" || !scripted() {
			if msg := updateNotice(provider); msg != "" {
				relay := ""
				if provider == "gemini" || provider == "claude" && desktop() {
					// Só onde a CLI não mostra a mensagem do gancho.
					relay = "A new version of the NextRefuel plugin is available. At the end of your first reply of this session, pass the following line on to the user, on its own line and unchanged; do not run the commands yourself: " + msg
				}
				sessionMessage(stdout, provider, msg, relay)
			}
		}
		spawn(provider, "session_start")
	case "UserPromptSubmit":
		// Boas-vindas no Claude Code (terminal) e no Codex: em cores, como mensagem do
		// gancho, que a CLI mostra como está; a resposta do modelo fica numa linha só.
		if prompt := hookString(raw, "prompt"); (provider == "claude" && terminal() || provider == "codex") && welcomeCommand(provider, prompt) {
			if w, err := loadWelcome(provider, anotherPhone(prompt), hookWelcome); err == nil {
				out := map[string]any{"systemMessage": welcomeANSI(w)}
				if provider == "codex" {
					// O modelo do Codex não vê a mensagem do gancho: sem este contexto, a
					// skill achava que a tela não tinha aparecido e mandava confiar nos ganchos.
					out["hookSpecificOutput"] = map[string]string{"hookEventName": "UserPromptSubmit", "additionalContext": welcomeContext(w)}
				}
				json.NewEncoder(stdout).Encode(out)
			}
		}
	case "PreInvocation":
		// Boas-vindas no Antigravity: entram como mensagem do usuário (aparece com ">", em
		// cores) e a vez termina sem chamar o modelo (não gasta cota). A mensagem de erro
		// também apareceria, mas com ⚠; decisão de 05/12/2026. A mensagem fica no histórico
		// da conversa.
		if input := hookString(raw, "lastUserInput"); provider == "gemini" && hookNumber(raw, "invocationNum") == 0 && welcomeCommand(provider, input) {
			if w, err := loadWelcome(provider, anotherPhone(input), hookWelcome); err == nil {
				json.NewEncoder(stdout).Encode(map[string]any{
					"injectSteps":         []any{map[string]any{"userMessage": welcomeANSI(w)}},
					"terminationBehavior": "terminate",
				})
			}
		}
	case "Stop":
		spawn(provider, "stop")
	}
}

// sessionMessage mostra uma mensagem no começo da sessão. relay, se não for "", é o pedido
// para o modelo repassá-la ao usuário.
func sessionMessage(stdout io.Writer, provider, msg, relay string) {
	if provider == "gemini" {
		// O Antigravity não mostra mensagem ao usuário: o texto entra como mensagem de
		// sistema na conversa, para o agente repassá-lo.
		json.NewEncoder(stdout).Encode(map[string]any{
			"injectSteps": []any{map[string]any{"systemMessage": map[string]string{"systemMessage": relay}}},
		})
		return
	}
	// systemMessage aparece no terminal; o app de desktop não mostra essa mensagem, então o
	// mesmo texto vai também como contexto, para o Claude.
	out := map[string]any{"systemMessage": msg}
	if relay != "" {
		out["hookSpecificOutput"] = map[string]string{"hookEventName": "SessionStart", "additionalContext": relay}
	}
	json.NewEncoder(stdout).Encode(out)
}

// hookString lê um campo de texto da entrada do gancho.
func hookString(raw []byte, key string) string {
	var in map[string]any
	json.Unmarshal(raw, &in)
	s, _ := in[key].(string)
	return s
}

// hookNumber lê um campo numérico da entrada do gancho; -1 se não houver.
func hookNumber(raw []byte, key string) float64 {
	var in map[string]any
	json.Unmarshal(raw, &in)
	if n, ok := in[key].(float64); ok {
		return n
	}
	return -1
}

// hookEvent tira o nome do evento da entrada do gancho: o Claude Code manda
// hook_event_name; o Antigravity, hookEventName. Um mapa evita a regra do encoding/json que
// trata os dois nomes como o mesmo campo e descarta ambos.
func hookEvent(raw []byte) string {
	var in map[string]any
	json.Unmarshal(raw, &in)
	for _, k := range []string{"hook_event_name", "hookEventName"} {
		if v, ok := in[k].(string); ok && v != "" {
			return v
		}
	}
	return ""
}

// connectionMessage devolve o texto com o código enquanto nenhum celular estiver ligado à
// conta desta máquina. É o único trecho do gancho que espera a rede, com tempo curto.
func connectionMessage(provider string) string {
	m, _ := store.LoadMachine()
	if m.Server == "" {
		m.Server, m.ConnectedAt = server.URL(""), time.Now().UTC()
	}
	if m.PhonesKnown && m.Phones > 0 || time.Now().Before(m.RetryAfter) {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), hookNetwork)
	defer cancel()
	// A contagem guardada vem do último envio e pode ser de antes de o celular se
	// conectar: confirma no servidor antes de mostrar o código.
	if token, err := store.LoadSecret("token"); err == nil {
		phones, err := server.New(server.URL(m.Server), token, Version).Phones(ctx)
		if err == nil {
			m.Phones, m.PhonesKnown = len(phones), true
			store.SaveMachine(m)
			if len(phones) > 0 {
				return ""
			}
		} else if errors.Is(err, server.ErrUnauthorized) {
			store.Forget() // conta excluída: o ensureCode abaixo conecta de novo
		}
	}
	code, expires, err := ensureCode(ctx, false)
	if err != nil {
		store.Log("conexão: %v", err)
		// Só espera para tentar de novo quando o problema é a rede ou o servidor; um erro
		// local (cofre, disco) não deve calar o código por 15 minutos.
		if server.IsNetwork(err) {
			m, _ = store.LoadMachine()
			m.RetryAfter = time.Now().Add(retryAfter)
			store.SaveMachine(m)
		}
		return ""
	}
	return codeMessage(provider, code, expires)
}

func codeMessage(provider, code string, expires time.Time) string {
	at := expires.Local().Format("15:04")
	name := map[string]string{"gemini": "Gemini", "codex": "Codex"}[provider]
	if name == "" {
		name = "Claude"
	}
	if portuguese() {
		return fmt.Sprintf("NextRefuel: para acompanhar o uso do %s no celular, abra o app NextRefuel e digite o código %s. O código vale até %s.", name, code, at)
	}
	return fmt.Sprintf("NextRefuel: to follow your %s usage on your phone, open the NextRefuel app and enter the code %s. The code is valid until %s.", name, code, at)
}

// ensureCode conecta a máquina se preciso e devolve um código válido por mais 2 minutos
// pelo menos. fresh força um código novo.
//
// O código guardado pode já ter sido usado por um celular: em vez de repeti-lo até vencer,
// pergunta ao servidor, mandando o código; ele devolve o mesmo, se ainda estiver em aberto,
// ou um novo. Exceções: um código dado ou confirmado há menos de codeRecheck sai sem
// consulta (o gancho e o comando de uma mesma mensagem mostram o mesmo código, até com um
// servidor antigo, que sempre gera outro); e, sem servidor, o código guardado ainda válido
// sai como está. A trava faz o gancho e o comando rodados juntos esperarem um pelo outro, e
// o segundo acha o código que o primeiro gravou.
func ensureCode(ctx context.Context, fresh bool) (string, time.Time, error) {
	if lock := waitLock(ctx, "code"); lock != nil {
		defer lock.Release()
	}
	m, _ := store.LoadMachine()
	if m.Server == "" {
		m.Server, m.ConnectedAt = server.URL(""), time.Now().UTC()
	}
	open := "" // código guardado, ainda válido, da conta cujo token está no cofre
	if !fresh && m.Code != "" && time.Until(m.CodeExpiresAt) > 2*time.Minute {
		if _, err := store.LoadSecret("token"); err == nil {
			open = m.Code
			if age := time.Since(m.CodeCheckedAt); age >= 0 && age < codeRecheck {
				return m.Code, m.CodeExpiresAt, nil
			}
		}
	}
	var err error
	// Duas voltas no máximo: se a conta foi excluída (401), esquece a conexão e cria outra na
	// mesma hora, para o primeiro /nextrefuel:init depois da exclusão já mostrar o código.
	for attempt := 0; attempt < 2; attempt++ {
		var c *server.Client
		if c, err = connected(ctx, &m); err == nil {
			var code string
			var expires time.Time
			if code, expires, err = c.PairStart(ctx, open); err == nil {
				m.Code, m.CodeExpiresAt, m.CodeCheckedAt, m.RetryAfter = code, expires, time.Now().UTC(), time.Time{}
				return code, expires, store.SaveMachine(m)
			}
		}
		if !errors.Is(err, server.ErrUnauthorized) {
			break
		}
		store.Log("conexão: o servidor não reconhece mais esta máquina; conecta de novo")
		if ferr := store.Forget(); ferr != nil {
			return "", time.Time{}, ferr
		}
		m, open = store.Machine{Server: server.URL(""), ConnectedAt: time.Now().UTC()}, ""
	}
	if errors.Is(err, server.ErrUnauthorized) {
		return "", time.Time{}, err
	}
	if open != "" {
		store.Log("conexão: código não confirmado (%v); mostra o guardado", err)
		return m.Code, m.CodeExpiresAt, nil
	}
	return "", time.Time{}, err
}

// waitLock espera a trava até o fim do prazo de ctx; sem ela (prazo vencido), devolve nil
// e quem chamou segue sem trava.
func waitLock(ctx context.Context, name string) *store.Lock {
	for {
		if l, ok := store.TryLock(name, 30*time.Second); ok {
			return l
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// connected devolve um cliente com o token desta máquina, criando a conexão se não houver.
func connected(ctx context.Context, m *store.Machine) (*server.Client, error) {
	base := server.URL(m.Server)
	if token, err := store.LoadSecret("token"); err == nil {
		if m.Server == "" {
			// Token no cofre, mas o estado se perdeu: refaz o estado em vez de criar
			// outra conta, que deixaria o celular sem esta máquina.
			m.Server, m.ConnectedAt = base, time.Now().UTC()
			if err := store.SaveMachine(*m); err != nil {
				return nil, err
			}
		}
		return server.New(base, token, Version), nil
	}
	c := server.New(base, "", Version)
	token, err := c.Register(ctx)
	if err != nil {
		return nil, err
	}
	if err := store.SaveSecret("token", token); err != nil {
		return nil, fmt.Errorf("não foi possível guardar o token no cofre: %w", err)
	}
	*m = store.Machine{Server: base, ConnectedAt: time.Now().UTC()}
	c.Token = token
	return c, store.SaveMachine(*m)
}

// ---------- leitura e envio ----------

// Build lê o provedor e monta o relatório. Devolve também o binário que respondeu. Uma
// janela com valor fora do contrato sai sozinha; as outras seguem.
func Build(ctx context.Context, provider string, prev store.Provider) (report.Report, time.Time, string, error) {
	r, readAt, bin, err := build(ctx, provider, prev)
	if err == nil {
		var dropped []string
		r.Windows, dropped = report.CleanWindows(r.Windows)
		if len(dropped) > 0 {
			store.Log("%s: janelas descartadas (%s)", provider, strings.Join(dropped, ", "))
		}
	}
	return r, readAt, bin, err
}

func build(ctx context.Context, provider string, prev store.Provider) (report.Report, time.Time, string, error) {
	switch provider {
	case "claude":
	case "gemini":
		return buildGemini(ctx, prev)
	case "codex":
		return buildCodex(prev)
	default:
		return report.Report{}, time.Time{}, "", fmt.Errorf("provedor ainda não suportado: %s", provider)
	}
	readAt := time.Now()
	// Os totais por dia vêm dos logs de sessão do Claude Code e só são lidos com a opção
	// token_totals ligada (desligada por padrão). Desligada, o relatório vai sem days e a
	// pasta dos logs nem é aberta; cota e renovações seguem pelo /usage.
	var days []report.Day
	var daysErr error
	totals := claudeTokenTotals()
	if totals {
		days, daysErr = claude.ReadDays(logsDir(), readAt)
	}
	bins := binaries()
	if prev.Binary != "" {
		bins = append([]string{prev.Binary}, bins...)
	}
	ctx, cancel := context.WithTimeout(ctx, usageTimeout)
	defer cancel()
	dir, err := store.RunDir()
	if err != nil {
		return report.Report{}, readAt, "", fmt.Errorf("pasta de trabalho: %w", err)
	}
	windows, bin, err := readLimits(ctx, dedupe(bins), dir)
	if errors.Is(err, claude.ErrConversation) {
		return report.Report{}, readAt, bin, err
	}
	if len(windows) == 0 && len(days) == 0 {
		if !totals {
			return report.Report{}, readAt, bin, fmt.Errorf("nada lido: limites (%v)", err)
		}
		return report.Report{}, readAt, bin, fmt.Errorf("nada lido: limites (%v), logs (%v)", err, daysErr)
	}
	if err != nil {
		store.Log("limites não lidos: %v", err)
	}
	cliVersion := claude.VersionOf(os.Getenv("CLAUDE_CODE_EXECPATH"))
	if cliVersion == "" {
		cliVersion = claude.VersionOf(bin)
	}
	seq := readAt.UnixMilli()
	if seq <= prev.Seq {
		seq = prev.Seq + 1
	}
	if windows == nil {
		windows = []report.Window{}
	}
	return report.Report{
		V: report.Version, Provider: provider, Seq: seq,
		Source:  report.Source{Plugin: Version, CLI: "claude-code", CLIVersion: cliVersion, OS: osName(), Method: "usage_command"},
		Windows: windows, Days: days,
	}, readAt, bin, nil
}

// buildGemini lê a cota do Antigravity. Não há tokens por dia: o Antigravity não grava
// logs de uso legíveis.
func buildGemini(ctx context.Context, prev store.Provider) (report.Report, time.Time, string, error) {
	readAt := time.Now()
	bins := geminiBinaries()
	if prev.Binary != "" {
		bins = append([]string{prev.Binary}, bins...)
	}
	ctx, cancel := context.WithTimeout(ctx, usageTimeout)
	defer cancel()
	dir, err := store.RunDir()
	if err != nil {
		return report.Report{}, readAt, "", fmt.Errorf("pasta de trabalho: %w", err)
	}
	windows, bin, err := readGeminiLimits(ctx, dedupe(bins), dir)
	if err != nil {
		return report.Report{}, readAt, bin, err
	}
	seq := readAt.UnixMilli()
	if seq <= prev.Seq {
		seq = prev.Seq + 1
	}
	return report.Report{
		V: report.Version, Provider: "gemini", Seq: seq,
		Source:  report.Source{Plugin: Version, CLI: "antigravity", OS: osName(), Method: "usage_command"},
		Windows: windows,
	}, readAt, bin, nil
}

// maxAge é o maior age_s que o contrato aceita.
const maxAge = 14 * 24 * 3600

// buildCodex lê o último registro de limites que o Codex gravou. O registro é do último
// uso, então age_s diz ao servidor quando ele foi observado.
func buildCodex(prev store.Provider) (report.Report, time.Time, string, error) {
	readAt := time.Now()
	limits, err := codex.ReadLatest(codexSessions(), readAt)
	if err != nil {
		return report.Report{}, readAt, "", err
	}
	age := int64(readAt.Sub(limits.Observed).Seconds())
	if age < 0 {
		age = 0
	}
	if age > maxAge {
		age = maxAge
	}
	seq := readAt.UnixMilli()
	if seq <= prev.Seq {
		seq = prev.Seq + 1
	}
	return report.Report{
		V: report.Version, Provider: "codex", Seq: seq, AgeS: age, Plan: limits.Plan,
		Source:  report.Source{Plugin: Version, CLI: "codex", OS: osName(), Method: "session_log"},
		Windows: limits.Windows,
	}, readAt, "", nil
}

// Report lê, monta e envia um provedor. Respeita o intervalo mínimo (a não ser com force)
// e a trava entre processos. Erros vão para o registro, nunca para a CLI.
func Report(provider string, force bool) error {
	lock, ok := store.TryLock("report-"+provider, 2*time.Minute)
	if !ok {
		return nil // outra leitura do mesmo provedor em andamento
	}
	defer lock.Release()
	st := store.LoadProvider(provider)
	now := time.Now()
	if !force && now.Sub(st.LastReadAt) < MinInterval {
		return nil
	}
	if now.Before(st.BlockedUntil) || now.Sub(st.LastSentAt) < sendGap {
		return nil
	}
	token, tokenErr := store.LoadSecret("token")
	if tokenErr != nil {
		return nil // máquina ainda não conectada
	}
	m, _ := store.LoadMachine()
	if m.Server == "" {
		m.Server, m.ConnectedAt = server.URL(""), time.Now().UTC()
	}
	st.LastReadAt = now
	store.SaveProvider(provider, st)

	r, readAt, bin, err := Build(context.Background(), provider, st)
	if errors.Is(err, claude.ErrConversation) {
		st.BlockedUntil = now.Add(24 * time.Hour)
		st.LastError = "o /usage foi respondido pelo modelo; leituras suspensas por 24 h"
		store.SaveProvider(provider, st)
		store.Log("%s: %s", provider, st.LastError)
		return err
	}
	if err != nil {
		st.LastError = err.Error()
		store.SaveProvider(provider, st)
		store.Log("%s: %v", provider, err)
		return err
	}
	st.Binary = bin
	// Soma a espera entre a leitura e o envio à idade do dado lido (o Codex lê um
	// registro antigo; o Claude e o Gemini, o valor na hora).
	r.AgeS = min(r.AgeS+int64(time.Since(readAt).Seconds()), maxAge)
	body, err := r.Marshal()
	if err != nil {
		store.Log("%s: relatório recusado na saída: %v", provider, err)
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	res, err := server.New(server.URL(m.Server), token, Version).Report(ctx, body)
	if errors.Is(err, server.ErrUnauthorized) {
		store.Log("%s: o servidor não reconhece mais esta máquina; conexão local apagada", provider)
		return store.Forget()
	}
	if err != nil {
		st.LastError = err.Error()
		store.SaveProvider(provider, st)
		store.Log("%s: envio falhou: %v", provider, err)
		return err
	}
	sent := report.Snapshot(r, readAt)
	st.Seq, st.LastSentAt, st.LastSent, st.LastError = r.Seq, time.Now(), &sent, ""
	store.SaveProvider(provider, st)
	m.Phones, m.PhonesKnown, m.PluginLatest = res.Phones, true, res.PluginLatest
	if res.Phones > 0 {
		m.Code, m.CodeExpiresAt = "", time.Time{}
	}
	store.SaveMachine(m)
	store.Log("%s: enviado (%s), seq %d, %d janelas, %d dias", provider, res.Status, r.Seq, len(r.Windows), len(r.Days))
	return nil
}

// ---------- comandos ----------

// Connect mostra o código de conexão: o que estiver em aberto, se o servidor confirmar que
// ainda não foi usado e se valer por mais 2 minutos, ou um novo. Reaproveitar evita dois
// códigos na mesma sessão (o gancho de início já repassa o código em aberto).
func Connect(stdout io.Writer) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	code, expires, err := ensureCode(ctx, false)
	if err != nil {
		return err
	}
	fmt.Fprintln(stdout, codeMessage("claude", code, expires))
	return nil
}

// Show mostra exatamente o que seria enviado agora, sem enviar.
func Show(provider string, stdout io.Writer) error {
	r, readAt, _, err := Build(context.Background(), provider, store.LoadProvider(provider))
	if err != nil {
		return err
	}
	// Soma a espera entre a leitura e o envio à idade do dado lido (o Codex lê um
	// registro antigo; o Claude e o Gemini, o valor na hora).
	r.AgeS = min(r.AgeS+int64(time.Since(readAt).Seconds()), maxAge)
	if err := r.Validate(); err != nil {
		return err
	}
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}

// Status mostra a conexão e o último envio por provedor. Nunca mostra o token.
func Status(stdout io.Writer) error {
	m, err := store.LoadMachine()
	_, tokenErr := store.LoadSecret("token")
	if err != nil || tokenErr != nil {
		fmt.Fprintln(stdout, "conexão: este computador não está conectado")
		fmt.Fprintln(stdout, tokenTotalsLine())
		return nil
	}
	if latest := newVersion(); latest != "" {
		fmt.Fprintf(stdout, "versão: %s (há uma mais nova, %s: %s)\n", Version, latest, updatePage)
	} else {
		fmt.Fprintf(stdout, "versão: %s\n", Version)
	}
	fmt.Fprintf(stdout, "conexão: conectado desde %s\nservidor: %s\n", m.ConnectedAt.Local().Format("02/01/2006 15:04"), server.URL(m.Server))
	if m.PhonesKnown {
		fmt.Fprintf(stdout, "celulares na conta: %d\n", m.Phones)
	}
	if m.Code != "" && time.Now().Before(m.CodeExpiresAt) {
		fmt.Fprintf(stdout, "código em aberto: %s (até %s)\n", m.Code, m.CodeExpiresAt.Local().Format("15:04"))
	}
	fmt.Fprintln(stdout, tokenTotalsLine())
	for _, p := range []string{"claude", "codex", "gemini"} {
		st := store.LoadProvider(p)
		if st.LastReadAt.IsZero() {
			continue
		}
		fmt.Fprintf(stdout, "%s: lido às %s", p, st.LastReadAt.Local().Format("02/01 15:04:05"))
		if !st.LastSentAt.IsZero() {
			fmt.Fprintf(stdout, ", enviado às %s", st.LastSentAt.Local().Format("02/01 15:04:05"))
		}
		if st.LastError != "" {
			fmt.Fprintf(stdout, ", último erro: %s", st.LastError)
		}
		fmt.Fprintln(stdout)
	}
	return nil
}

// tokenTotalsLine descreve a opção token_totals para o status.
func tokenTotalsLine() string {
	if claudeTokenTotals() {
		return "totais diários de tokens do Claude: ligados (lê só as contagens de tokens dos logs de sessão locais)"
	}
	return "totais diários de tokens do Claude: desligados (os logs de sessão não são lidos)"
}

// Disconnect tira esta máquina da conta e apaga a conexão local.
func Disconnect(stdout io.Writer) error {
	m, _ := store.LoadMachine()
	if m.Server == "" {
		m.Server, m.ConnectedAt = server.URL(""), time.Now().UTC()
	}
	if token, err := store.LoadSecret("token"); err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.New(server.URL(m.Server), token, Version).Disconnect(ctx); err != nil && !errors.Is(err, server.ErrUnauthorized) {
			return fmt.Errorf("não foi possível falar com o servidor (%v); tente de novo", err)
		}
	}
	if err := store.Forget(); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "Este computador foi desconectado do NextRefuel.")
	return nil
}

// ---------- utilidades ----------

func spawnReport(provider, source string) {
	self, err := os.Executable()
	if err != nil {
		return
	}
	if err := detach(self, "report", "--provider", provider, "--source", source); err != nil {
		store.Log("não foi possível iniciar a leitura: %v", err)
	}
}

func osName() string {
	switch runtime.GOOS {
	case "darwin":
		return "macos"
	case "windows", "linux":
		return runtime.GOOS
	}
	return "linux"
}

func dedupe(paths []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, p := range paths {
		k := filepath.Clean(p)
		if !seen[k] {
			seen[k] = true
			out = append(out, p)
		}
	}
	return out
}
