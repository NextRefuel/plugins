package claude

import (
	"bufio"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"nextrefuel.dev/plugins/core/internal/report"
)

// Days é quantos dias, contando hoje, entram no relatório.
const Days = 7

// LogsDir é onde o Claude Code grava as sessões.
func LogsDir() string {
	if base := os.Getenv("CLAUDE_CONFIG_DIR"); base != "" {
		return filepath.Join(base, "projects")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".claude", "projects")
}

type logLine struct {
	Timestamp string `json:"timestamp"`
	RequestID string `json:"requestId"`
	Message   struct {
		ID    string `json:"id"`
		Usage *struct {
			Input      int64 `json:"input_tokens"`
			Output     int64 `json:"output_tokens"`
			CacheWrite int64 `json:"cache_creation_input_tokens"`
			CacheRead  int64 `json:"cache_read_input_tokens"`
		} `json:"usage"`
	} `json:"message"`
}

type entry struct {
	when                         time.Time
	input, output, write, cached int64
}

// ReadDays soma os tokens dos logs por dia, no fuso da máquina, dos últimos Days dias.
// O log repete a mesma resposta em várias linhas, então a chave é (id da mensagem, id da
// requisição) e vale o maior valor de cada campo. Só os números saem daqui: nenhum
// texto, caminho ou nome de projeto.
func ReadDays(root string, now time.Time) ([]report.Day, error) {
	if st, err := os.Stat(root); err != nil || !st.IsDir() {
		return nil, err
	}
	first := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).AddDate(0, 0, -(Days - 1))
	responses := map[[2]string]*entry{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".jsonl") {
			return nil
		}
		if info, err := d.Info(); err != nil || info.ModTime().Before(first) {
			return nil // sem escrita no período: não tem resposta nova
		}
		f, err := os.Open(path)
		if err != nil {
			return nil
		}
		defer f.Close()
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 64*1024), 16*1024*1024)
		for n := 0; sc.Scan(); n++ {
			line := sc.Bytes()
			if !strings.Contains(string(line), `"usage"`) {
				continue
			}
			var l logLine
			if json.Unmarshal(line, &l) != nil || l.Message.Usage == nil {
				continue
			}
			when, err := time.Parse(time.RFC3339Nano, l.Timestamp)
			if err != nil || when.Before(first) {
				continue
			}
			id := l.Message.ID
			if id == "" {
				id = path + ":" + strconv.Itoa(n)
			}
			k := [2]string{id, l.RequestID}
			e := responses[k]
			if e == nil {
				e = &entry{when: when}
				responses[k] = e
			}
			u := l.Message.Usage
			e.input, e.output = max(e.input, u.Input), max(e.output, u.Output)
			e.write, e.cached = max(e.write, u.CacheWrite), max(e.cached, u.CacheRead)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	days := make([]report.Day, Days)
	index := map[string]int{}
	for i := range days {
		date := first.AddDate(0, 0, i).Format("2006-01-02")
		days[i].Date = date
		index[date] = i
	}
	for _, e := range responses {
		if i, ok := index[e.when.In(now.Location()).Format("2006-01-02")]; ok {
			days[i].Tokens += e.input + e.output + e.write
			days[i].CacheRead += e.cached
		}
	}
	return days, nil
}
