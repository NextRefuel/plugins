// Package codex lê a cota do Codex nos registros de sessão que o próprio Codex grava na
// máquina (evento token_count). Não abre processo nem rede e não gasta cota.
package codex

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"nextrefuel.dev/plugins/core/internal/report"
)

// filesScanned: o Codex grava os limites a cada resposta, então bastam as sessões mais
// recentes.
const filesScanned = 5

// SessionsDir devolve a pasta de sessões do Codex (CODEX_HOME ou ~/.codex).
func SessionsDir() string {
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		if h, err := os.UserHomeDir(); err == nil {
			home = filepath.Join(h, ".codex")
		}
	}
	return filepath.Join(home, "sessions")
}

type slot struct {
	Used    *float64 `json:"used_percent"`
	Minutes int64    `json:"window_minutes"`
	Resets  int64    `json:"resets_at"`
}

type record struct {
	Timestamp time.Time `json:"timestamp"`
	Payload   struct {
		Type   string `json:"type"`
		Limits *struct {
			Primary   *slot  `json:"primary"`
			Secondary *slot  `json:"secondary"`
			Plan      string `json:"plan_type"`
		} `json:"rate_limits"`
	} `json:"payload"`
}

// Limits é a última leitura de limites encontrada.
type Limits struct {
	Windows  []report.Window
	Observed time.Time // quando o Codex gravou o registro
	Plan     string
}

var plans = map[string]bool{"free": true, "pro": true, "plus": true, "team": true, "business": true, "enterprise": true}

// ReadLatest procura o registro token_count mais recente. Só os campos de limites são
// lidos; prompts e respostas das mesmas sessões são ignorados (as linhas sem
// "token_count" nem são decodificadas).
func ReadLatest(dir string, now time.Time) (Limits, error) {
	type file struct {
		path string
		mod  time.Time
	}
	var files []file
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".jsonl") {
			if info, err := d.Info(); err == nil {
				files = append(files, file{p, info.ModTime()})
			}
		}
		return nil
	})
	if len(files) == 0 {
		return Limits{}, errors.New("nenhuma sessão do Codex nesta máquina")
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.After(files[j].mod) })
	if len(files) > filesScanned {
		files = files[:filesScanned]
	}
	var newest *record
	for _, f := range files {
		fh, err := os.Open(f.path)
		if err != nil {
			continue
		}
		r := bufio.NewReaderSize(fh, 64<<10)
		for {
			line, err := r.ReadBytes('\n')
			if bytes.Contains(line, []byte(`"token_count"`)) {
				var rec record
				if json.Unmarshal(line, &rec) == nil && rec.Payload.Type == "token_count" && rec.Payload.Limits != nil &&
					(newest == nil || rec.Timestamp.After(newest.Timestamp)) {
					newest = &rec
				}
			}
			if err == io.EOF || err != nil {
				break
			}
		}
		fh.Close()
	}
	if newest == nil {
		return Limits{}, errors.New("as sessões do Codex não têm registro de limites")
	}
	out := Limits{Observed: newest.Timestamp}
	if plans[newest.Payload.Limits.Plan] {
		out.Plan = newest.Payload.Limits.Plan
	}
	for _, s := range []*slot{newest.Payload.Limits.Primary, newest.Payload.Limits.Secondary} {
		if s == nil || s.Used == nil || s.Minutes <= 0 {
			continue
		}
		used := *s.Used
		if used < 0 || used > 100 {
			continue
		}
		w := report.Window{Key: fmt.Sprintf("codex-%d", s.Minutes), WindowS: s.Minutes * 60}
		if s.Resets > 0 {
			reset := time.Unix(s.Resets, 0)
			if !reset.After(now) {
				// Renovou depois do último uso: nada foi usado na janela nova.
				used = 0
			} else {
				// O servidor conta a renovação a partir do momento da leitura (age_s).
				in := int64(reset.Sub(newest.Timestamp).Seconds())
				if in < 0 {
					in = 0
				}
				w.ResetsInS = &in
			}
		}
		w.Percent = &used
		out.Windows = append(out.Windows, w)
	}
	if len(out.Windows) == 0 {
		return out, errors.New("registro de limites do Codex sem janelas")
	}
	return out, nil
}
