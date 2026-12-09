// Package report monta e confere o relatório v2 (ADR 0005). Só os campos desta lista
// saem da máquina; o servidor recusa qualquer outro.
package report

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
)

const (
	Version    = 2
	MaxWindows = 8
	MaxDays    = 14
)

// Providers, CLIs, sistemas, métodos e planos aceitos. Um valor novo entra por uma versão
// nova do contrato, nunca por texto livre.
var (
	Providers = set("claude", "gemini", "codex")
	CLIs      = set("claude-code", "codex", "antigravity")
	Systems   = set("windows", "macos", "linux")
	Methods   = set("hook_input", "statusline", "usage_command", "app_server", "session_log")
	Plans     = set("free", "pro", "max", "plus", "team", "business", "enterprise")
)

var (
	keyPattern     = regexp.MustCompile(`^[a-z0-9_-]{1,40}$`)
	versionPattern = regexp.MustCompile(`^\d{1,4}(\.\d{1,4}){1,3}([-+][0-9A-Za-z.-]{1,20})?$`)
	datePattern    = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
)

type Report struct {
	V        int      `json:"v"`
	Provider string   `json:"provider"`
	Seq      int64    `json:"seq"`
	AgeS     int64    `json:"age_s"`
	Source   Source   `json:"source"`
	Windows  []Window `json:"windows"`
	Days     []Day    `json:"days,omitempty"`
	Plan     string   `json:"plan,omitempty"`
}

type Source struct {
	Plugin     string `json:"plugin"`
	CLI        string `json:"cli"`
	CLIVersion string `json:"cli_version,omitempty"`
	OS         string `json:"os"`
	Method     string `json:"method"`
}

// Window é uma janela de cota. ResetsInS conta a partir do momento da leitura, o mesmo
// de AgeS: renovação = (chegada − age_s) + resets_in_s.
type Window struct {
	Key       string   `json:"key"`
	Percent   *float64 `json:"percent_used,omitempty"`
	ResetsInS *int64   `json:"resets_in_s,omitempty"`
	WindowS   int64    `json:"window_s,omitempty"`
}

type Day struct {
	Date      string `json:"date"`
	Tokens    int64  `json:"tokens"`
	CacheRead int64  `json:"cache_read"`
}

// Validate aplica as regras do ADR 0005 ao relatório já montado.
func (r Report) Validate() error {
	switch {
	case r.V != Version:
		return fmt.Errorf("v deve ser %d", Version)
	case !Providers[r.Provider]:
		return fmt.Errorf("provider fora da lista")
	case r.Seq <= 0:
		return fmt.Errorf("seq deve ser positivo")
	case r.AgeS < 0 || r.AgeS > 14*24*3600:
		return fmt.Errorf("age_s fora do intervalo")
	case !versionPattern.MatchString(r.Source.Plugin):
		return fmt.Errorf("source.plugin inválido")
	case !CLIs[r.Source.CLI]:
		return fmt.Errorf("source.cli fora da lista")
	case r.Source.CLIVersion != "" && !versionPattern.MatchString(r.Source.CLIVersion):
		return fmt.Errorf("source.cli_version inválido")
	case !Systems[r.Source.OS]:
		return fmt.Errorf("source.os fora da lista")
	case !Methods[r.Source.Method]:
		return fmt.Errorf("source.method fora da lista")
	case len(r.Windows) > MaxWindows:
		return fmt.Errorf("janelas demais")
	case len(r.Days) > MaxDays:
		return fmt.Errorf("dias demais")
	case len(r.Days) > 0 && r.Provider != "claude":
		return fmt.Errorf("days só vale para o claude")
	case r.Plan != "" && !Plans[r.Plan]:
		return fmt.Errorf("plan fora da lista")
	}
	if err := r.windowsError(); err != nil {
		return err
	}
	dates := map[string]bool{}
	for _, d := range r.Days {
		if !datePattern.MatchString(d.Date) || dates[d.Date] || d.Tokens < 0 || d.CacheRead < 0 {
			return fmt.Errorf("dia inválido ou repetido")
		}
		dates[d.Date] = true
	}
	return nil
}

func (r Report) windowsError() error {
	keys := map[string]bool{}
	for _, w := range r.Windows {
		if !keyPattern.MatchString(w.Key) || keys[w.Key] {
			return fmt.Errorf("chave de janela inválida ou repetida")
		}
		keys[w.Key] = true
		if w.Percent != nil && (math.IsNaN(*w.Percent) || *w.Percent < 0 || *w.Percent > 100) {
			return fmt.Errorf("percent_used fora de 0 a 100")
		}
		if w.ResetsInS != nil && (*w.ResetsInS < 0 || *w.ResetsInS > 400*24*3600) {
			return fmt.Errorf("resets_in_s fora do intervalo")
		}
		if w.WindowS < 0 || w.WindowS > 400*24*3600 {
			return fmt.Errorf("window_s fora do intervalo")
		}
	}
	return nil
}

// CleanWindows tira as janelas que o contrato recusaria (chave inválida ou repetida, valor
// fora da faixa), para uma leitura estranha não derrubar o relatório inteiro. Devolve as
// que ficaram e as chaves das que saíram.
func CleanWindows(ws []Window) ([]Window, []string) {
	kept := make([]Window, 0, len(ws))
	var dropped []string
	keys := map[string]bool{}
	for _, w := range ws {
		probe := Report{V: Version, Windows: []Window{w}}
		if keys[w.Key] || probe.windowsError() != nil || len(kept) == MaxWindows {
			dropped = append(dropped, fmt.Sprintf("%q", w.Key))
			continue
		}
		keys[w.Key] = true
		kept = append(kept, w)
	}
	return kept, dropped
}

// Marshal valida e serializa. Nada sai sem passar por aqui.
func (r Report) Marshal() ([]byte, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return json.Marshal(r)
}

func set(values ...string) map[string]bool {
	m := make(map[string]bool, len(values))
	for _, v := range values {
		m[v] = true
	}
	return m
}
