package codex

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReadLatestPicksNewestRecord(t *testing.T) {
	now := time.Date(2026, 12, 5, 6, 0, 0, 0, time.UTC)
	got, err := ReadLatest("testdata/sessions", now)
	if err != nil {
		t.Fatal(err)
	}
	observed := time.Date(2026, 12, 5, 1, 32, 21, 169e6, time.UTC)
	if !got.Observed.Equal(observed) || got.Plan != "free" || len(got.Windows) != 1 {
		t.Fatalf("leitura = %+v", got)
	}
	w := got.Windows[0]
	if w.Key != "codex-43200" || *w.Percent != 4 || w.WindowS != 43200*60 {
		t.Errorf("janela = %+v", w)
	}
	want := int64(time.Unix(1798586656, 0).Sub(observed).Seconds())
	if w.ResetsInS == nil || *w.ResetsInS != want {
		t.Errorf("renova em %v, esperava %d (contado do registro)", w.ResetsInS, want)
	}
}

func TestResetPassedMeansNothingUsed(t *testing.T) {
	got, err := ReadLatest("testdata/sessions", time.Unix(1798586656+60, 0))
	if err != nil {
		t.Fatal(err)
	}
	if w := got.Windows[0]; *w.Percent != 0 || w.ResetsInS != nil {
		t.Errorf("depois da renovação deveria vir 0%% sem horário: %+v", w)
	}
}

func TestNoSessions(t *testing.T) {
	if _, err := ReadLatest(t.TempDir(), time.Now()); err == nil {
		t.Error("sem sessões deveria falhar")
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.jsonl"), []byte(`{"timestamp":"2026-12-04T22:00:00Z","payload":{"type":"message"}}`+"\n"), 0o600)
	if _, err := ReadLatest(dir, time.Now()); err == nil {
		t.Error("sessão sem token_count deveria falhar")
	}
}
