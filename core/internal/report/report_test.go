package report

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func ptr[T any](v T) *T { return &v }

func valid() Report {
	return Report{
		V: 2, Provider: "claude", Seq: 1, AgeS: 3,
		Source:  Source{Plugin: "0.1.0", CLI: "claude-code", CLIVersion: "2.1.335", OS: "windows", Method: "usage_command"},
		Windows: []Window{{Key: "five_hour", Percent: ptr(16.0), ResetsInS: ptr(int64(13740)), WindowS: 18000}},
		Days:    []Day{{Date: "2026-12-05", Tokens: 80, CacheRead: 100}},
	}
}

func TestValidate(t *testing.T) {
	if err := valid().Validate(); err != nil {
		t.Fatal(err)
	}
	bad := map[string]func(*Report){
		"versão":        func(r *Report) { r.V = 1 },
		"provedor":      func(r *Report) { r.Provider = "gpt" },
		"seq":           func(r *Report) { r.Seq = 0 },
		"método":        func(r *Report) { r.Source.Method = "x" },
		"sistema":       func(r *Report) { r.Source.OS = "C:\\Users\\fulano" },
		"versão livre":  func(r *Report) { r.Source.CLIVersion = "2.1 (projeto secreto)" },
		"chave":         func(r *Report) { r.Windows[0].Key = "weekly:opus" },
		"percentual":    func(r *Report) { r.Windows[0].Percent = ptr(101.0) },
		"renovação":     func(r *Report) { r.Windows[0].ResetsInS = ptr(int64(-1)) },
		"repetida":      func(r *Report) { r.Windows = append(r.Windows, r.Windows[0]) },
		"data":          func(r *Report) { r.Days[0].Date = "ontem" },
		"days no codex": func(r *Report) { r.Provider = "codex" },
		"plano":         func(r *Report) { r.Plan = "ultra" },
	}
	for name, mutate := range bad {
		r := valid()
		r.Windows = append([]Window(nil), r.Windows...)
		r.Days = append([]Day(nil), r.Days...)
		mutate(&r)
		if r.Validate() == nil {
			t.Errorf("%s: deveria ser recusado", name)
		}
	}
}

// O JSON gerado só pode ter as chaves do esquema compartilhado com o servidor.
func TestMarshalMatchesSchemaKeys(t *testing.T) {
	raw, err := os.ReadFile("../../../contracts/report-v2.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Properties map[string]struct {
			Properties map[string]any `json:"properties"`
			Items      struct {
				Properties map[string]any `json:"properties"`
			} `json:"items"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	out, err := valid().Marshal()
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	json.Unmarshal(out, &doc)
	for k, v := range doc {
		prop, ok := schema.Properties[k]
		if !ok {
			t.Errorf("campo %q fora do esquema", k)
			continue
		}
		allowed := prop.Properties
		if allowed == nil {
			allowed = prop.Items.Properties
		}
		check := func(m map[string]any) {
			for sub := range m {
				if _, ok := allowed[sub]; !ok {
					t.Errorf("campo %s.%s fora do esquema", k, sub)
				}
			}
		}
		switch x := v.(type) {
		case map[string]any:
			check(x)
		case []any:
			for _, item := range x {
				check(item.(map[string]any))
			}
		}
	}
}

func TestDiffers(t *testing.T) {
	at := time.Unix(1_800_000_000, 0)
	base := Snapshot(valid(), at)
	same := valid()
	same.Windows[0].Percent = ptr(16.9)
	same.Windows[0].ResetsInS = ptr(int64(13740 - 60))
	if Differs(base, Snapshot(same, at.Add(time.Minute))) {
		t.Error("menos de 1 ponto e mesma renovação não é mudança")
	}
	moved := valid()
	moved.Windows[0].Percent = ptr(17.0)
	if !Differs(base, Snapshot(moved, at)) {
		t.Error("1 ponto é mudança")
	}
	renewed := valid()
	renewed.Windows[0].ResetsInS = ptr(int64(18000))
	if !Differs(base, Snapshot(renewed, at)) {
		t.Error("renovação nova é mudança")
	}
	more := valid()
	more.Days[0].Tokens = 2000
	if !Differs(base, Snapshot(more, at)) {
		t.Error("total do dia mudou")
	}
}

func TestShort(t *testing.T) {
	for n, want := range map[int64]string{999: "999", 1000: "1.0K", 1830000: "1.8M", 99_960_000: "100M", 24_100_000_000: "24.1B"} {
		if got := Short(n); got != want {
			t.Errorf("Short(%d) = %s, esperava %s", n, got, want)
		}
	}
	if !strings.HasSuffix(Short(120_000_000), "M") {
		t.Error("milhões")
	}
}
