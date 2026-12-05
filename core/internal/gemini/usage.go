// Package gemini lê a cota do Antigravity (modelos Gemini e de terceiros) na máquina.
package gemini

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"nextrefuel.dev/plugins/core/internal/claude"
	"nextrefuel.dev/plugins/core/internal/report"
)

// usageAnswer é a parte da saída do `agy -p /usage --output-format json` que interessa.
type usageAnswer struct {
	NumTurns int `json:"num_turns"`
	Usage    struct {
		Total int `json:"total_tokens"`
	} `json:"usage"`
	Command *struct {
		Data struct {
			Groups []struct {
				Name    string `json:"name"`
				Buckets []struct {
					ID        string   `json:"id"`
					Window    string   `json:"window"`
					Remaining *float64 `json:"remaining_fraction"`
					Reset     string   `json:"reset_time"`
				} `json:"buckets"`
			} `json:"groups"`
		} `json:"data"`
	} `json:"command"`
}

var notKey = regexp.MustCompile(`[^a-z0-9_-]+`)

// windowSeconds traduz o nome da janela do Antigravity. Nomes desconhecidos ficam sem
// duração (o app mostra só o percentual).
func windowSeconds(name string) int64 {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "weekly", "week", "7d":
		return 7 * 24 * 3600
	case "daily", "day", "24h":
		return 24 * 3600
	case "5h", "five_hour", "5_hour", "5-hour":
		return 5 * 3600
	}
	return 0
}

// DecodeUsage converte a resposta do /usage nas janelas do contrato. now é o momento da
// leitura. Se a resposta veio do modelo (conversa), devolve claude.ErrConversation.
func DecodeUsage(out []byte, now time.Time) ([]report.Window, error) {
	var a usageAnswer
	if err := json.Unmarshal(bytes.TrimSpace(out), &a); err != nil {
		return nil, fmt.Errorf("saída do /usage ilegível: %w", err)
	}
	if a.NumTurns > 0 || a.Usage.Total > 0 {
		return nil, claude.ErrConversation
	}
	if a.Command == nil {
		return nil, errors.New("o /usage respondeu sem a cota")
	}
	var windows []report.Window
	for _, g := range a.Command.Data.Groups {
		for _, b := range g.Buckets {
			key := strings.Trim(notKey.ReplaceAllString(strings.ToLower(b.ID), "-"), "-")
			if key == "" || b.Remaining == nil || *b.Remaining < 0 || *b.Remaining > 1 {
				continue
			}
			if len(key) > 40 {
				key = key[:40]
			}
			used := math.Round((1-*b.Remaining)*1000) / 10
			w := report.Window{Key: key, Percent: &used, WindowS: windowSeconds(b.Window)}
			// 1970 = janela ainda não começou (nada usado): sem horário de renovação.
			if b.Reset != "" && !strings.HasPrefix(b.Reset, "1970") {
				if t, err := time.Parse(time.RFC3339, b.Reset); err == nil {
					in := int64(t.Sub(now).Seconds())
					if in < 0 {
						in = 0
					}
					w.ResetsInS = &in
				}
			}
			windows = append(windows, w)
			if len(windows) == report.MaxWindows {
				return windows, nil
			}
		}
	}
	return windows, nil
}

// Binaries devolve os `agy` a tentar: o do PATH e os lugares de instalação conhecidos.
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
	if p, err := exec.LookPath("agy"); err == nil {
		add(p)
	}
	if base := os.Getenv("LOCALAPPDATA"); base != "" {
		add(filepath.Join(base, "agy", "bin", "agy.exe"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		add(filepath.Join(home, ".local", "bin", "agy"))
	}
	add("/opt/homebrew/bin/agy")
	add("/usr/local/bin/agy")
	return out
}

// ReadLimits roda `agy -p /usage` em cada binário até um responder com a cota. O argumento
// vai direto ao processo, sem shell: no Git Bash o "/usage" viraria caminho de arquivo e a
// pergunta iria ao modelo.
func ReadLimits(ctx context.Context, binaries []string, dir string) ([]report.Window, string, error) {
	var reasons []string
	for _, bin := range binaries {
		start := time.Now()
		cmd := exec.CommandContext(ctx, bin, "-p", "/usage", "--output-format", "json")
		cmd.Dir = dir
		cmd.Env = claude.ChildEnv(os.Environ())
		hide(cmd)
		out, err := cmd.Output()
		if ctx.Err() != nil {
			return nil, "", errors.New("/usage demorou demais")
		}
		if err != nil && len(out) == 0 {
			reasons = append(reasons, fmt.Sprintf("%s: %v", filepath.Base(bin), err))
			continue
		}
		windows, err := DecodeUsage(out, start)
		if errors.Is(err, claude.ErrConversation) {
			return nil, bin, err
		}
		if err != nil {
			reasons = append(reasons, fmt.Sprintf("%s: %v", filepath.Base(bin), err))
			continue
		}
		if len(windows) > 0 {
			return windows, bin, nil
		}
		reasons = append(reasons, filepath.Base(bin)+": resposta sem cotas")
	}
	if len(reasons) == 0 {
		return nil, "", errors.New("nenhum agy encontrado")
	}
	return nil, "", errors.New(strings.Join(reasons, "; "))
}
