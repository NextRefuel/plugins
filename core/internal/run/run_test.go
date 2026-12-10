package run

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"nextrefuel.dev/plugins/core/internal/claude"
	"nextrefuel.dev/plugins/core/internal/codex"
	"nextrefuel.dev/plugins/core/internal/gemini"
	"nextrefuel.dev/plugins/core/internal/report"
	"nextrefuel.dev/plugins/core/internal/server"
	"nextrefuel.dev/plugins/core/internal/store"
)

// fakeServer imita as rotas que o núcleo usa e guarda o que recebeu.
type fakeServer struct {
	mu       sync.Mutex
	phones   int
	revoked  bool
	reports  []map[string]any
	codes    int
	register int
	auth     []string
	// Códigos de conexão: o em aberto, se já foi usado, o que cada pedido mandou e se o
	// servidor é antigo (ignora o corpo e sempre gera outro).
	open    string
	openExp time.Time
	used    bool
	sent    []string
	old     bool
	// Versão mais nova dos plugins que o servidor informa ("" = servidor antigo).
	latest string
}

func (f *fakeServer) handler(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.auth = append(f.auth, r.Header.Get("authorization"))
	// Cada registro é uma conta nova, com outro token; só o último vale.
	authed := r.Header.Get("authorization") == fmt.Sprintf("Bearer tok-%d-0123456789abcdefgh", f.register) && !f.revoked
	switch {
	case r.Method == "POST" && r.URL.Path == "/register":
		f.register++
		f.revoked, f.open, f.used = false, "", false
		w.WriteHeader(201)
		fmt.Fprintf(w, `{"user_id":"u%d","collector_token":"tok-%d-0123456789abcdefgh"}`, f.register, f.register)
	case r.Method == "POST" && r.URL.Path == "/pair/start" && authed:
		var body struct {
			Code string `json:"code"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		f.sent = append(f.sent, body.Code)
		if f.old || body.Code == "" || body.Code != f.open || f.used {
			f.codes++
			f.open, f.openExp, f.used = "ABCD-EFG"+string(rune('0'+f.codes)), time.Now().Add(10*time.Minute).UTC(), false
		}
		json.NewEncoder(w).Encode(map[string]any{"code": f.open, "expires_at": f.openExp})
	case r.Method == "POST" && r.URL.Path == "/v2/reports" && authed:
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		f.reports = append(f.reports, body)
		answer := map[string]any{"status": "mudou", "phones": f.phones}
		if f.latest != "" {
			answer["plugin_latest"] = f.latest
		}
		json.NewEncoder(w).Encode(answer)
	case r.Method == "GET" && r.URL.Path == "/v2/phones" && authed:
		phones := []map[string]any{}
		for i := 0; i < f.phones; i++ {
			phones = append(phones, map[string]any{"id": fmt.Sprintf("p%d", i), "connected_at": time.Now().UTC()})
		}
		json.NewEncoder(w).Encode(map[string]any{"phones": phones})
	case r.Method == "DELETE" && r.URL.Path == "/v2/machine" && authed:
		f.revoked = true
		io.WriteString(w, `{"ok":true}`)
	default:
		w.WriteHeader(401)
		io.WriteString(w, `{"error":"não autorizado"}`)
	}
}

func setup(t *testing.T) *fakeServer {
	t.Helper()
	f := &fakeServer{}
	srv := httptest.NewServer(http.HandlerFunc(f.handler))
	t.Cleanup(srv.Close)
	t.Setenv("NEXTREFUEL_HOME", t.TempDir())
	t.Setenv("NEXTREFUEL_SERVER", srv.URL)
	t.Setenv(claude.InnerEnv, "")
	t.Setenv("LANG", "pt_BR.UTF-8")
	t.Setenv("CLAUDE_CODE_EXECPATH", "")
	// Fora de um gancho do Claude Code: a opção token_totals vem do que foi gravado.
	t.Setenv(tokenTotalsEnv, "")
	t.Setenv(pluginRootEnv, "")
	pct, in := 16.0, int64(3600)
	// Caminho montado com o separador do sistema, para a versão sair dele em qualquer SO.
	bin := filepath.Join(string(filepath.Separator)+"x", "claude-code", "2.1.335", "abc", "claude.exe")
	readLimits = func(context.Context, []string, string) ([]report.Window, string, error) {
		return []report.Window{{Key: "five_hour", Percent: &pct, ResetsInS: &in, WindowS: 18000}}, bin, nil
	}
	binaries = func() []string { return nil }
	logsDir = func() string { return t.TempDir() }
	spawned := 0
	spawn = func(string, string) { spawned++ }
	sendGap = 0
	t.Cleanup(func() {
		readLimits, binaries, logsDir, spawn = claude.ReadLimits, claude.Binaries, claude.LogsDir, spawnReport
		sendGap = 30 * time.Second
	})
	return f
}

func hook(t *testing.T, event string) string {
	t.Helper()
	var out bytes.Buffer
	Hook("claude", strings.NewReader(`{"hook_event_name":"`+event+`","session_id":"s","cwd":"C:\\projeto-secreto"}`), &out)
	return out.String()
}

func TestFirstSessionShowsCodeThenStopsAfterPhone(t *testing.T) {
	f := setup(t)

	out := hook(t, "SessionStart")
	var msg struct {
		SystemMessage string `json:"systemMessage"`
		Specific      struct {
			Event   string `json:"hookEventName"`
			Context string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(out), &msg); err != nil || !strings.Contains(msg.SystemMessage, "ABCD-EFG1") {
		t.Fatalf("esperava a mensagem com o código, veio %q", out)
	}
	if !strings.Contains(msg.SystemMessage, "digite o código") {
		t.Errorf("texto em português: %q", msg.SystemMessage)
	}
	// O app de desktop não mostra systemMessage: o código vai também no contexto do Claude.
	if msg.Specific.Event != "SessionStart" || !strings.Contains(msg.Specific.Context, "ABCD-EFG1") {
		t.Errorf("contexto sem o código: %+v", msg.Specific)
	}
	// Segunda sessão com o código ainda válido: mesmo código, sem nova conta.
	if out := hook(t, "SessionStart"); !strings.Contains(out, "ABCD-EFG1") || f.register != 1 || f.codes != 1 {
		t.Fatalf("deveria reaproveitar o código: %q (contas %d, códigos %d)", out, f.register, f.codes)
	}

	// Primeiro envio: o servidor ainda não tem celular.
	if err := Report("claude", false); err != nil {
		t.Fatal(err)
	}
	if len(f.reports) != 1 {
		t.Fatalf("esperava 1 envio, veio %d", len(f.reports))
	}
	got := f.reports[0]
	if got["v"].(float64) != 2 || got["provider"] != "claude" || got["source"].(map[string]any)["cli_version"] != "2.1.335" {
		t.Errorf("relatório: %v", got)
	}
	raw, _ := json.Marshal(got)
	if strings.Contains(string(raw), "projeto-secreto") {
		t.Error("o caminho do projeto não pode sair da máquina")
	}

	// Dentro do intervalo mínimo: não lê de novo.
	Report("claude", false)
	if len(f.reports) != 1 {
		t.Fatalf("intervalo mínimo ignorado: %d envios", len(f.reports))
	}

	// O celular digitou o código: o próximo envio informa, e a mensagem some.
	f.phones = 1
	if err := Report("claude", true); err != nil {
		t.Fatal(err)
	}
	if out := hook(t, "SessionStart"); out != "" {
		t.Fatalf("com celular conectado não deveria haver mensagem: %q", out)
	}
	seq1, seq2 := f.reports[0]["seq"].(float64), f.reports[1]["seq"].(float64)
	if seq2 <= seq1 {
		t.Errorf("seq precisa crescer: %v depois de %v", seq2, seq1)
	}
}

func TestRevokedMachineForgetsConnection(t *testing.T) {
	f := setup(t)
	hook(t, "SessionStart")
	f.revoked = true // desconectado pelo app
	Report("claude", true)
	if _, err := store.LoadSecret("token"); err == nil {
		t.Fatal("o token deveria ter sido apagado")
	}
	if _, err := store.LoadMachine(); err == nil {
		t.Fatal("o estado da máquina deveria ter sido apagado")
	}
}

func TestDisconnect(t *testing.T) {
	f := setup(t)
	hook(t, "SessionStart")
	var out bytes.Buffer
	if err := Disconnect(&out); err != nil {
		t.Fatal(err)
	}
	if !f.revoked || !strings.Contains(out.String(), "desconectado") {
		t.Fatalf("desconexão: revogado=%v saída=%q", f.revoked, out.String())
	}
	if _, err := store.LoadSecret("token"); err == nil {
		t.Fatal("token continua no cofre")
	}
}

func TestInnerSessionDoesNothing(t *testing.T) {
	f := setup(t)
	t.Setenv(claude.InnerEnv, "1")
	if out := hook(t, "SessionStart"); out != "" || f.register != 0 {
		t.Fatalf("sessão filha não pode conectar nem mostrar nada: %q", out)
	}
}

func TestConversationBlocksReads(t *testing.T) {
	f := setup(t)
	hook(t, "SessionStart")
	readLimits = func(context.Context, []string, string) ([]report.Window, string, error) {
		return nil, "x", claude.ErrConversation
	}
	Report("claude", true)
	Report("claude", true)
	if len(f.reports) != 0 {
		t.Fatalf("nada deveria ser enviado: %d", len(f.reports))
	}
	if st := store.LoadProvider("claude"); time.Until(st.BlockedUntil) < 23*time.Hour {
		t.Fatalf("leituras deveriam ficar suspensas: %+v", st)
	}
}

func TestServerDownIsSilent(t *testing.T) {
	setup(t)
	t.Setenv("NEXTREFUEL_SERVER", "http://127.0.0.1:1")
	if out := hook(t, "SessionStart"); out != "" {
		t.Fatalf("sem servidor o gancho fica calado: %q", out)
	}
}

func TestEnglishMessage(t *testing.T) {
	setup(t)
	t.Setenv("LANG", "en_US.UTF-8")
	if out := hook(t, "SessionStart"); !strings.Contains(out, "enter the code") {
		t.Fatalf("mensagem em inglês: %q", out)
	}
}

// Servidor que aceita a conexão mas falha: a próxima sessão não espera de novo.
func TestNetworkFailureBacksOff(t *testing.T) {
	setup(t)
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(503)
	}))
	defer srv.Close()
	t.Setenv("NEXTREFUEL_SERVER", srv.URL)
	hook(t, "SessionStart")
	hook(t, "SessionStart")
	if calls != 1 {
		t.Fatalf("depois da falha não deveria chamar o servidor de novo: %d chamadas", calls)
	}
}

// Envio recente: nem lê, porque o servidor recusaria (429).
func TestRecentSendSkipsRead(t *testing.T) {
	f := setup(t)
	sendGap = 30 * time.Second
	reads := 0
	inner := readLimits
	readLimits = func(ctx context.Context, b []string, d string) ([]report.Window, string, error) {
		reads++
		return inner(ctx, b, d)
	}
	hook(t, "SessionStart")
	Report("claude", true)
	Report("claude", true)
	if reads != 1 || len(f.reports) != 1 {
		t.Fatalf("esperava 1 leitura e 1 envio, veio %d e %d", reads, len(f.reports))
	}
}

// Estado perdido com o token no cofre: refaz o estado, não cria outra conta.
func TestLostStateKeepsAccount(t *testing.T) {
	f := setup(t)
	hook(t, "SessionStart")
	os.Remove(filepath.Join(store.Dir(), "machine.json"))
	hook(t, "SessionStart")
	if f.register != 1 {
		t.Fatalf("criou outra conta: %d registros", f.register)
	}
	if m, err := store.LoadMachine(); err != nil || m.Server == "" {
		t.Fatalf("estado não foi refeito: %+v %v", m, err)
	}
}

func TestGeminiHookAndReport(t *testing.T) {
	f := setup(t)
	pct, in := 25.6, int64(7200)
	readGeminiLimits = func(context.Context, []string, string) ([]report.Window, string, error) {
		return []report.Window{{Key: "gemini-weekly", Percent: &pct, ResetsInS: &in, WindowS: 604800}}, `C:\agy\bin\agy.exe`, nil
	}
	geminiBinaries = func() []string { return nil }
	t.Cleanup(func() { readGeminiLimits, geminiBinaries = gemini.ReadLimits, gemini.Binaries })

	// O Antigravity manda hookEventName e só aceita injectSteps.
	var out bytes.Buffer
	Hook("gemini", strings.NewReader(`{"hookEventName":"SessionStart","conversationId":"c","cwd":"C:\\projeto"}`), &out)
	var msg struct {
		Steps []struct {
			System struct {
				Text string `json:"systemMessage"`
			} `json:"systemMessage"`
		} `json:"injectSteps"`
	}
	if err := json.Unmarshal(out.Bytes(), &msg); err != nil || len(msg.Steps) != 1 ||
		!strings.Contains(msg.Steps[0].System.Text, "ABCD-EFG1") || !strings.Contains(msg.Steps[0].System.Text, "Gemini") {
		t.Fatalf("esperava injectSteps com o código e o nome Gemini, veio %q", out.String())
	}
	if strings.Contains(out.String(), "hookSpecificOutput") {
		t.Error("o formato do Claude não serve ao Antigravity")
	}

	if err := Report("gemini", true); err != nil {
		t.Fatal(err)
	}
	if len(f.reports) != 1 {
		t.Fatalf("relatórios = %d", len(f.reports))
	}
	r := f.reports[0]
	src := r["source"].(map[string]any)
	if r["provider"] != "gemini" || src["cli"] != "antigravity" || r["days"] != nil {
		t.Errorf("relatório do Gemini = %v", r)
	}
	// A mesma conta da máquina serve aos dois provedores: nenhum registro novo.
	if f.register != 1 {
		t.Errorf("registros = %d", f.register)
	}
}

func TestCodexReportFromSessionLog(t *testing.T) {
	f := setup(t)
	codexSessions = func() string { return "../codex/testdata/sessions" }
	t.Cleanup(func() { codexSessions = codex.SessionsDir })
	var out bytes.Buffer
	Hook("codex", strings.NewReader(`{"hook_event_name":"SessionStart","session_id":"s"}`), &out)
	if !strings.Contains(out.String(), "Codex") || !strings.Contains(out.String(), "additionalContext") {
		t.Fatalf("Codex usa o formato do Claude, com o nome Codex: %q", out.String())
	}
	if err := Report("codex", true); err != nil {
		t.Fatal(err)
	}
	r := f.reports[0]
	if r["provider"] != "codex" || r["plan"] != "free" || r["source"].(map[string]any)["method"] != "session_log" {
		t.Errorf("relatório do Codex = %v", r)
	}
	if age := r["age_s"].(float64); age <= 0 || age > 14*24*3600 {
		t.Errorf("age_s = %v", age)
	}
}

func TestWelcome(t *testing.T) {
	w := welcomeInfo{provider: "claude", code: "D4MZ-J7JM", expires: time.Date(2026, 12, 5, 16, 45, 0, 0, time.UTC), pt: true}
	ansi := welcomeANSI(w)
	lines := strings.Split(ansi, "\n")
	if lines[0] != "" || len(lines) != len(logo)+1 {
		t.Fatalf("o terminal deveria ter uma linha em branco e o logo: %q", ansi)
	}
	orange := "\x1b[38;2;217;119;87m"
	for _, want := range []string{orange + logo[0], "Boas-vindas ao NextRefuel", orange + "\x1b[1mD4MZ-J7JM", orange + "/nextrefuel:init"} {
		if !strings.Contains(ansi, want) {
			t.Errorf("faltou %q no terminal:\n%s", want, ansi)
		}
	}
	md := welcomeMarkdown(w)
	for _, want := range []string{"```\n     ●●●●●●\n", "**Boas-vindas ao NextRefuel**\n\n", "código `D4MZ-J7JM`", "rode `/nextrefuel:init`"} {
		if !strings.Contains(md, want) {
			t.Errorf("faltou %q no Markdown:\n%s", want, md)
		}
	}
	if strings.Contains(md, "\x1b") {
		t.Error("Markdown com código de cor")
	}
	w.provider, w.pt = "codex", false
	if en := welcomeMarkdown(w); !strings.Contains(en, "Tap Set up on Codex") || strings.Contains(en, "/nextrefuel:init") {
		t.Errorf("Codex em inglês:\n%s", en)
	}
	if !welcomeCommand("claude", " /nextrefuel:init ") || welcomeCommand("claude", "/nextrefuel:devices") || welcomeCommand("claude", "rode /nextrefuel:init") ||
		!welcomeCommand("codex", "$nextrefuel:init") || welcomeCommand("codex", "/nextrefuel:init") || !welcomeCommand("gemini", "/nextrefuel:init") {
		t.Error("reconhecimento do comando")
	}
	// Antigravity: primeira linha com o nome (ele descarta a linha em branco) e cor
	// explícita depois de cada trecho pintado, porque a base dele é a cor de erro.
	g := welcomeANSI(welcomeInfo{provider: "gemini", code: "D4MZ-J7JM", expires: w.expires, pt: true})
	if strings.HasPrefix(g, "\n") || !strings.Contains(g, "NextRefuel") || strings.Contains(g, "\x1b[39m") || !strings.Contains(g, "/nextrefuel:init") {
		t.Errorf("Antigravity:\n%q", g)
	}
	if c := welcomeANSI(welcomeInfo{provider: "codex", code: "X", expires: w.expires, pt: true}); !strings.Contains(c, "$nextrefuel:init") || !strings.HasPrefix(c, "\n") {
		t.Errorf("Codex:\n%q", c)
	}
}

func TestPhonesText(t *testing.T) {
	now := time.Date(2026, 12, 5, 17, 0, 0, 0, time.UTC)
	seen := now.Add(-3 * time.Minute)
	phones := []server.Phone{
		{ID: "a1b2c3d4e5f6", Name: "POCO X3 Pro", ConnectedAt: now.Add(-time.Hour), LastSeenAt: &seen, Push: true},
		{ID: "0f0f0f0f0f0f", Name: "x|y`z", ConnectedAt: now.Add(-50 * time.Hour)},
	}
	out := phonesText("claude", phones, now, true)
	for _, want := range []string{"celulares conectados (2)", "| POCO X3 Pro | `A1B2C3` |", "há 3 min | ativas |", "| x y z | `0F0F0F` |", "nenhuma ainda | desligadas |", "`/nextrefuel:init`"} {
		if !strings.Contains(out, want) {
			t.Errorf("faltou %q em:\n%s", want, out)
		}
	}
	none := phonesText("codex", nil, now, true)
	if !strings.Contains(none, "nenhum celular conectado") || !strings.Contains(none, "rode `$nextrefuel:init`") {
		t.Errorf("sem celular:\n%s", none)
	}
}

// logsWithToday cria uma pasta de logs do Claude Code com uma resposta de hoje e devolve a
// pasta e a data de hoje no fuso da máquina.
func logsWithToday(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "C--projeto")
	os.MkdirAll(dir, 0o755)
	now := time.Now()
	line := `{"timestamp":"` + now.UTC().Format(time.RFC3339) + `","requestId":"r1","message":{"id":"m1","usage":{"input_tokens":10,"output_tokens":5,"cache_creation_input_tokens":2,"cache_read_input_tokens":100}}}`
	os.WriteFile(filepath.Join(dir, "s.jsonl"), []byte(line+"\n"), 0o600)
	return root, now.Format("2006-01-02")
}

// Opção token_totals desligada (o padrão): o relatório vai sem days e a pasta dos logs de
// sessão nem é consultada, dentro e fora do gancho.
func TestTokenTotalsOffByDefault(t *testing.T) {
	f := setup(t)
	root, _ := logsWithToday(t)
	logsDir = func() string {
		t.Error("com a opção desligada a pasta dos logs não pode ser consultada")
		return root
	}
	hook(t, "SessionStart")

	// Fora do gancho, sem nada gravado.
	if err := Report("claude", true); err != nil {
		t.Fatal(err)
	}
	// Dentro do gancho, sem valor gravado no Claude Code: a variável não existe.
	t.Setenv(pluginRootEnv, filepath.Join(t.TempDir(), "plugin"))
	hook(t, "Stop")
	if err := Report("claude", true); err != nil {
		t.Fatal(err)
	}
	// Valor gravado como false.
	t.Setenv(tokenTotalsEnv, "false")
	hook(t, "Stop")
	if err := Report("claude", true); err != nil {
		t.Fatal(err)
	}
	if len(f.reports) != 3 {
		t.Fatalf("esperava 3 envios, veio %d", len(f.reports))
	}
	for i, r := range f.reports {
		if _, ok := r["days"]; ok {
			t.Errorf("envio %d com days: %v", i, r)
		}
		if w, _ := r["windows"].([]any); len(w) != 1 {
			t.Errorf("envio %d sem a cota: %v", i, r)
		}
	}
	if s := store.LoadSettings(); s.ClaudeTokenTotals {
		t.Error("a opção não pode ficar ligada")
	}

	var out bytes.Buffer
	if err := Show("claude", &out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), `"days"`) {
		t.Errorf("show com days: %s", out.String())
	}
	out.Reset()
	Status(&out)
	if !strings.Contains(out.String(), "tokens do Claude: desligados") {
		t.Errorf("status sem a opção: %s", out.String())
	}
}

// Opção ligada: days como antes. O gancho grava a opção para os comandos rodados fora
// dele (show, status), e desligar depois volta a não consultar os logs.
func TestTokenTotalsOnReadsLogs(t *testing.T) {
	f := setup(t)
	root, today := logsWithToday(t)
	reads := 0
	logsDir = func() string { reads++; return root }

	t.Setenv(pluginRootEnv, filepath.Join(t.TempDir(), "plugin"))
	t.Setenv(tokenTotalsEnv, "true")
	hook(t, "SessionStart")
	if err := Report("claude", true); err != nil {
		t.Fatal(err)
	}
	days, _ := f.reports[0]["days"].([]any)
	if len(days) != claude.Days {
		t.Fatalf("esperava %d dias, veio %v", claude.Days, f.reports[0])
	}
	last := days[len(days)-1].(map[string]any)
	if last["date"] != today || last["tokens"].(float64) != 17 || last["cache_read"].(float64) != 100 {
		t.Errorf("hoje: %v", last)
	}

	// Fora do gancho: vale o que o gancho gravou.
	t.Setenv(pluginRootEnv, "")
	t.Setenv(tokenTotalsEnv, "")
	var out bytes.Buffer
	if err := Show("claude", &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"days"`) {
		t.Errorf("show sem days: %s", out.String())
	}
	out.Reset()
	Status(&out)
	if !strings.Contains(out.String(), "tokens do Claude: ligados") {
		t.Errorf("status sem a opção: %s", out.String())
	}

	// O usuário desliga a opção: o próximo gancho grava, e nada mais consulta os logs.
	t.Setenv(pluginRootEnv, filepath.Join(t.TempDir(), "plugin"))
	t.Setenv(tokenTotalsEnv, "false")
	hook(t, "Stop")
	t.Setenv(pluginRootEnv, "")
	t.Setenv(tokenTotalsEnv, "")
	before := reads
	out.Reset()
	if err := Show("claude", &out); err != nil {
		t.Fatal(err)
	}
	if reads != before || strings.Contains(out.String(), `"days"`) {
		t.Errorf("desligada, os logs foram consultados (%d vezes) ou days saiu: %s", reads-before, out.String())
	}
}

// ageCode faz o código guardado parecer confirmado há mais de codeRecheck: a próxima ação
// pergunta ao servidor.
func ageCode(t *testing.T) {
	t.Helper()
	m, err := store.LoadMachine()
	if err != nil {
		t.Fatal(err)
	}
	m.CodeCheckedAt = time.Now().Add(-time.Hour)
	if err := store.SaveMachine(m); err != nil {
		t.Fatal(err)
	}
}

func mustCode(t *testing.T, fresh bool) (string, time.Time) {
	t.Helper()
	code, exp, err := ensureCode(context.Background(), fresh)
	if err != nil {
		t.Fatal(err)
	}
	return code, exp
}

// Código guardado ainda em aberto: o núcleo pergunta mandando o código e o servidor o
// devolve igual, com o mesmo vencimento.
func TestOpenCodeIsConfirmed(t *testing.T) {
	f := setup(t)
	code1, exp1 := mustCode(t, false)
	ageCode(t)
	code2, exp2 := mustCode(t, false)
	if code1 != "ABCD-EFG1" || code2 != code1 || !exp2.Equal(exp1) || f.codes != 1 {
		t.Fatalf("esperava o mesmo código: %s %v / %s %v (%d códigos)", code1, exp1, code2, exp2, f.codes)
	}
	if len(f.sent) != 2 || f.sent[0] != "" || f.sent[1] != "ABCD-EFG1" {
		t.Fatalf("o segundo pedido deveria levar o código guardado: %q", f.sent)
	}
}

// O celular já usou o código: o servidor devolve outro, que é gravado e mostrado por todos
// os caminhos.
func TestUsedCodeIsReplaced(t *testing.T) {
	f := setup(t)
	hook(t, "SessionStart")
	f.used = true
	ageCode(t)
	if out := hook(t, "SessionStart"); !strings.Contains(out, "ABCD-EFG2") {
		t.Fatalf("esperava o código novo no gancho: %q", out)
	}
	if f.sent[len(f.sent)-1] != "ABCD-EFG1" {
		t.Fatalf("o pedido deveria levar o código usado: %q", f.sent)
	}
	if m, _ := store.LoadMachine(); m.Code != "ABCD-EFG2" {
		t.Fatalf("código novo não foi gravado: %+v", m)
	}
	var out bytes.Buffer
	if err := Connect(&out); err != nil || !strings.Contains(out.String(), "ABCD-EFG2") {
		t.Fatalf("connect: %q %v", out.String(), err)
	}
}

// fresh força outro código: o pedido vai sem o guardado.
func TestFreshSendsNoCode(t *testing.T) {
	f := setup(t)
	mustCode(t, false)
	if code, _ := mustCode(t, true); code != "ABCD-EFG2" || f.sent[len(f.sent)-1] != "" {
		t.Fatalf("fresh: código %s, pedidos %q", code, f.sent)
	}
}

// Servidor antigo: ignora o código mandado e sempre gera outro. Continua funcionando, e uma
// mesma mensagem (gancho de boas-vindas e /nextrefuel:init) mostra um código só.
func TestOldServerIgnoresCode(t *testing.T) {
	f := setup(t)
	f.old = true
	t.Setenv("CLAUDE_CODE_ENTRYPOINT", "cli")
	mustCode(t, false)
	ageCode(t)
	var out bytes.Buffer
	Hook("claude", strings.NewReader(`{"hook_event_name":"UserPromptSubmit","prompt":"/nextrefuel:init"}`), &out)
	w, err := loadWelcome("claude", false, 15*time.Second)
	if err != nil || !strings.Contains(out.String(), "ABCD-EFG2") || w.code != "ABCD-EFG2" || f.codes != 2 {
		t.Fatalf("gancho %q, comando %q (%v), %d códigos", out.String(), w.code, err, f.codes)
	}
}

// O gancho e o comando da mesma mensagem rodando juntos, sem código guardado: a trava faz
// o segundo achar o código do primeiro.
func TestConcurrentCallsShareCode(t *testing.T) {
	f := setup(t)
	mustCode(t, false) // conta criada; o código fica para trás
	f.used = true
	ageCode(t)
	var wg sync.WaitGroup
	codes := make([]string, 4)
	for i := range codes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			codes[i], _, _ = ensureCode(context.Background(), false)
		}(i)
	}
	wg.Wait()
	for _, c := range codes {
		if c != "ABCD-EFG2" {
			t.Fatalf("códigos diferentes na mesma ação: %q (%d gerados)", codes, f.codes)
		}
	}
}

// Sem servidor e com o código guardado ainda válido: mostra o guardado, sem erro e sem
// suspender as próximas sessões. Sem código guardado, o erro segue (e o gancho suspende).
func TestOfflineKeepsOpenCode(t *testing.T) {
	setup(t)
	code, _ := mustCode(t, false)
	ageCode(t)
	t.Setenv("NEXTREFUEL_SERVER", "http://127.0.0.1:1")
	if got, _ := mustCode(t, false); got != code {
		t.Fatalf("offline: esperava %s, veio %s", code, got)
	}
	if out := hook(t, "SessionStart"); !strings.Contains(out, code) {
		t.Fatalf("offline: o gancho deveria mostrar o código guardado: %q", out)
	}
	if m, _ := store.LoadMachine(); !m.RetryAfter.IsZero() {
		t.Fatalf("não deveria suspender: %+v", m)
	}
	if _, _, err := ensureCode(context.Background(), true); err == nil {
		t.Fatal("fresh sem servidor deveria falhar")
	}
}

// Conta excluída no servidor: não mostra o código guardado e apaga a conexão.
// Conta excluída no app: o código guardado não aparece, a máquina se registra de novo na
// mesma chamada e o primeiro pedido depois da exclusão já mostra um código da conta nova.
func TestRevokedDropsOpenCode(t *testing.T) {
	f := setup(t)
	old, _ := mustCode(t, false)
	ageCode(t)
	f.revoked = true
	code, _ := mustCode(t, false)
	if code == "" || code == old {
		t.Fatalf("esperava um código novo, veio %q (antigo %q)", code, old)
	}
	if f.register != 2 {
		t.Fatalf("esperava um novo registro, houve %d", f.register)
	}
	if token, err := store.LoadSecret("token"); err != nil || token != "tok-2-0123456789abcdefgh" {
		t.Fatalf("o token da conta nova deveria estar no cofre: %q %v", token, err)
	}
}

// Conta excluída no app: o próximo envio esquece a conexão, e a sessão seguinte conecta
// de novo e mostra o código.
func TestDeletedAccountShowsCodeOnNextSession(t *testing.T) {
	f := setup(t)
	f.phones = 1
	hook(t, "SessionStart")
	Report("claude", true)
	f.revoked, f.phones = true, 0
	Report("claude", true)
	if out := hook(t, "SessionStart"); !strings.Contains(out, "ABCD-EFG") {
		t.Fatalf("esperava o código na sessão seguinte, veio %q", out)
	}
}

// Computador já conectado (por outro plugin): o init não gera código, diz que já está
// conectado, por quê e quem vê o uso. "novo" ainda dá código para mais um celular.
func TestWelcomeWhenAlreadyConnected(t *testing.T) {
	f := setup(t)
	f.phones = 1
	hook(t, "SessionStart")
	Report("claude", true) // o Claude Code já envia deste computador
	codes := f.codes
	t.Setenv("CLAUDE_CODE_ENTRYPOINT", "cli")

	w, err := loadWelcome("gemini", false, 15*time.Second)
	if err != nil || w.code != "" || len(w.phones) != 1 || f.codes != codes {
		t.Fatalf("esperava tela de conectado sem código: %+v %v (%d códigos)", w, err, f.codes-codes)
	}
	ansi := welcomeANSI(w)
	for _, want := range []string{"Este computador já está conectado", "O uso do Antigravity aparece", "o plugin do Claude Code já tinha conectado", "Nenhum celular novo ganhou acesso", "/nextrefuel:init novo", "em Conexões"} {
		if !strings.Contains(ansi, want) {
			t.Errorf("faltou %q:\n%s", want, ansi)
		}
	}
	md := welcomeMarkdown(w)
	text := md[strings.LastIndex(md, "```")+3:] // o texto depois do bloco do logo
	if strings.Contains(text, "``") || !strings.Contains(text, "`/nextrefuel:init novo`") {
		t.Errorf("Markdown:\n%s", md)
	}

	another, err := loadWelcome("gemini", true, 15*time.Second)
	if err != nil || another.code == "" || len(another.phones) != 0 {
		t.Fatalf("\"novo\" deveria dar código: %+v %v", another, err)
	}
	if !anotherPhone("/nextrefuel:init novo") || !anotherPhone("$nextrefuel:init NEW") || anotherPhone("/nextrefuel:init") {
		t.Error("reconhecimento do \"novo\"")
	}
}

// Muitos celulares: a lista para em três e diz quantos faltam; o texto continua abaixo do logo.
func TestWelcomeConnectedManyPhones(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	var phones []server.Phone
	for i := 0; i < 5; i++ {
		seenAt := now.Add(-time.Duration(i) * time.Hour)
		phones = append(phones, server.Phone{ID: fmt.Sprint(i), Name: fmt.Sprintf("Celular %d", i), ConnectedAt: now.Add(-48 * time.Hour), LastSeenAt: &seenAt})
	}
	phones[0].Name = ""
	w := welcomeInfo{provider: "codex", pt: false, phones: phones, others: []string{"Claude Code", "Antigravity"}}
	ansi := welcomeANSI(w)
	for _, want := range []string{"This computer is already connected", "Unnamed phone, last active", "and 2 more", "the Claude Code and Antigravity plugins had already", "$nextrefuel:init new", "under Connections"} {
		if !strings.Contains(ansi, want) {
			t.Errorf("faltou %q:\n%s", want, ansi)
		}
	}
	if strings.Contains(ansi, "Celular 3") {
		t.Error("mostrou mais de três celulares")
	}
	if last := strings.Split(ansi, "\n"); !strings.Contains(last[len(last)-1], "under Connections") || !strings.HasPrefix(last[len(last)-1], strings.Repeat(" ", 16)) {
		t.Errorf("a última linha deveria vir abaixo do logo, alinhada:\n%s", ansi)
	}
	w.pt = true
	if pt := welcomeANSI(w); !strings.Contains(pt, "os plugins do Claude Code e do Antigravity já tinham conectado") {
		t.Errorf("plural:\n%s", pt)
	}
}

// Dois celulares de mesmo nome: o usado por último vem primeiro, cada um com o seu acesso.
func TestWelcomeSameNamePhones(t *testing.T) {
	recent, old := time.Now().Add(-time.Minute), time.Now().Add(-50*time.Hour)
	w := welcomeInfo{provider: "codex", pt: true, phones: []server.Phone{
		{ID: "a", Name: "POCO X3 Pro", ConnectedAt: old, LastSeenAt: &old},
		{ID: "b", Name: "POCO X3 Pro", ConnectedAt: old, LastSeenAt: &recent},
	}}
	ansi := welcomeANSI(w)
	first, second := strings.Index(ansi, "último acesso hoje às"), strings.Index(ansi, "último acesso em ")
	if first < 0 || second < 0 || first > second {
		t.Errorf("ordem ou texto do último acesso:\n%s", ansi)
	}
}

// Codex: o modelo recebe o que a tela mostrou, para não pedir /hooks à toa.
func TestCodexWelcomeContext(t *testing.T) {
	f := setup(t)
	f.phones = 1
	hook(t, "SessionStart")
	Report("codex", true)
	var out bytes.Buffer
	Hook("codex", strings.NewReader(`{"hook_event_name":"UserPromptSubmit","prompt":"$nextrefuel:init"}`), &out)
	if !strings.Contains(out.String(), `"additionalContext":"The NextRefuel plugin has just shown the user its welcome screen: this computer is already connected`) {
		t.Errorf("contexto do Codex: %s", out.String())
	}
}
