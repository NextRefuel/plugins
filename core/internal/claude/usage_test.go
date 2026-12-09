package claude

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func saoPaulo(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func TestParseUsageRealSample(t *testing.T) {
	raw, err := os.ReadFile("testdata/usage-2.1.335.json")
	if err != nil {
		t.Fatal(err)
	}
	text, err := DecodeUsage(raw)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 5, 2, 0, 0, 0, saoPaulo(t))
	got := ParseUsage(text, now)
	if len(got) != 2 {
		t.Fatalf("esperava 2 janelas, veio %d", len(got))
	}
	five, week := got[0], got[1]
	if five.Key != "five_hour" || *five.Percent != 16 || five.WindowS != 18000 {
		t.Errorf("5h errada: %+v", five)
	}
	if want := int64((3*60 + 49) * 60); *five.ResetsInS != want {
		t.Errorf("5h renova em %d s, esperava %d", *five.ResetsInS, want)
	}
	if week.Key != "weekly" || *week.Percent != 29 || week.WindowS != 604800 {
		t.Errorf("semana errada: %+v", week)
	}
	wantWeek := time.Date(2026, 12, 9, 0, 59, 0, 0, saoPaulo(t)).Sub(now)
	if *week.ResetsInS != int64(wantWeek.Seconds()) {
		t.Errorf("semana renova em %d s, esperava %d", *week.ResetsInS, int64(wantWeek.Seconds()))
	}
}

func TestParseUsageVariants(t *testing.T) {
	now := time.Date(2026, 12, 31, 23, 0, 0, 0, saoPaulo(t))
	text := strings.Join([]string{
		"Current session: 3.5% used · resets 1am (America/Sao_Paulo)",
		"Current week (all models): 100% used · resets Jan 2, 9am (America/Sao_Paulo)",
		"Current week (Sonnet only): 7% used",
		"Current week (Opus): 250% used · resets Jan 3, 1am",
		"Something else: 50% used",
	}, "\n")
	got := ParseUsage(text, now)
	if len(got) != 3 {
		t.Fatalf("esperava 3 janelas, veio %d: %+v", len(got), got)
	}
	if *got[0].ResetsInS != 2*3600 {
		t.Errorf("1am do dia seguinte: %d", *got[0].ResetsInS)
	}
	if want := time.Date(2027, 1, 2, 9, 0, 0, 0, saoPaulo(t)).Sub(now); *got[1].ResetsInS != int64(want.Seconds()) {
		t.Errorf("virada de ano: %d", *got[1].ResetsInS)
	}
	if got[2].Key != "weekly-sonnet-only" || got[2].ResetsInS != nil || *got[2].Percent != 7 {
		t.Errorf("janela por modelo: %+v", got[2])
	}
}

func TestParseUsageOldVersionWithoutPercent(t *testing.T) {
	if got := ParseUsage("You are currently using your subscription to power your Claude Code usage", time.Now()); len(got) != 0 {
		t.Fatalf("versão antiga não deveria render janelas: %+v", got)
	}
}

func TestDecodeUsageRejectsConversation(t *testing.T) {
	_, err := DecodeUsage([]byte(`{"result":"Your usage is 16%","num_turns":1,"total_cost_usd":0.03}`))
	if err != ErrConversation {
		t.Fatalf("esperava ErrConversation, veio %v", err)
	}
}

func TestChildEnv(t *testing.T) {
	env := ChildEnv([]string{"PATH=x", "CLAUDE_CODE_USER_EMAIL=a@b", "CLAUDE_CONFIG_DIR=c", "ANTHROPIC_API_KEY=k", "NEXTREFUEL_INNER=0", "claude_plugin_root=r"})
	joined := strings.Join(env, "|")
	for _, banned := range []string{"EMAIL", "ANTHROPIC", "NEXTREFUEL_INNER=0", "plugin_root"} {
		if strings.Contains(joined, banned) {
			t.Errorf("%s não deveria passar: %s", banned, joined)
		}
	}
	for _, kept := range []string{"PATH=x", "CLAUDE_CONFIG_DIR=c", "NEXTREFUEL_INNER=1"} {
		if !strings.Contains(joined, kept) {
			t.Errorf("%s deveria passar: %s", kept, joined)
		}
	}
}

func TestReadDays(t *testing.T) {
	root := t.TempDir()
	loc := saoPaulo(t)
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, loc)
	lines := []string{
		// mesma resposta repetida: vale o maior de cada campo
		`{"timestamp":"2026-12-05T13:00:00Z","requestId":"r1","message":{"id":"m1","usage":{"input_tokens":10,"output_tokens":5,"cache_creation_input_tokens":0,"cache_read_input_tokens":100}}}`,
		`{"timestamp":"2026-12-05T13:00:01Z","requestId":"r1","message":{"id":"m1","usage":{"input_tokens":10,"output_tokens":50,"cache_creation_input_tokens":20,"cache_read_input_tokens":100}}}`,
		// 02:30Z do dia 5 ainda é dia 4 em São Paulo
		`{"timestamp":"2026-12-05T02:30:00Z","requestId":"r2","message":{"id":"m2","usage":{"input_tokens":1000,"output_tokens":0,"cache_read_input_tokens":7}}}`,
		// fora dos 7 dias
		`{"timestamp":"2026-11-20T12:00:00Z","requestId":"r3","message":{"id":"m3","usage":{"input_tokens":999}}}`,
		`{"type":"user","message":{"content":"segredo do projeto"}}`,
		`{"timestamp":"2026-12-05T14:00:00Z","message":{"id":"m4","usage":`, /* linha cortada */
	}
	dir := filepath.Join(root, "C--projeto")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "s.jsonl"), []byte(strings.Join(lines, "\n")), 0o600)
	days, err := ReadDays(root, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(days) != Days || days[0].Date != "2026-11-29" || days[6].Date != "2026-12-05" {
		t.Fatalf("dias errados: %+v", days)
	}
	if days[6].Tokens != 80 || days[6].CacheRead != 100 {
		t.Errorf("hoje: %+v", days[6])
	}
	if days[5].Tokens != 1000 || days[5].CacheRead != 7 {
		t.Errorf("ontem: %+v", days[5])
	}
}

func TestReadDaysWithoutLogs(t *testing.T) {
	days, err := ReadDays(filepath.Join(t.TempDir(), "nada"), time.Now())
	if err == nil || days != nil {
		t.Fatalf("sem pasta deveria dar erro: %v %v", days, err)
	}
}

func TestParseResetEmpty(t *testing.T) {
	for _, text := range []string{"", "   ", " at "} {
		if _, ok := parseReset(text, "", time.Now()); ok {
			t.Errorf("parseReset(%q) deveria falhar sem pânico", text)
		}
	}
}
