package gemini

import (
	"errors"
	"os"
	"testing"
	"time"

	"nextrefuel.dev/plugins/core/internal/claude"
)

func TestDecodeRealSample(t *testing.T) {
	raw, err := os.ReadFile("testdata/usage-1.5.24.json")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 5, 6, 0, 0, 0, time.UTC)
	windows, err := DecodeUsage(raw, now)
	if err != nil || len(windows) != 1 {
		t.Fatalf("DecodeUsage = %+v, %v", windows, err)
	}
	w := windows[0]
	if w.Key != "gemini-weekly" || *w.Percent != 25.6 || w.WindowS != 7*24*3600 {
		t.Errorf("janela = %+v (percentual %v)", w, *w.Percent)
	}
	want := int64(time.Date(2026, 12, 12, 0, 16, 37, 0, time.UTC).Sub(now).Seconds())
	if w.ResetsInS == nil || *w.ResetsInS != want {
		t.Errorf("renova em %v, esperava %d", w.ResetsInS, want)
	}
}

func TestDecodeThirdPartyAndUnstarted(t *testing.T) {
	raw := []byte(`{"num_turns":0,"usage":{"total_tokens":0},"command":{"name":"usage","data":{"groups":[
		{"name":"Gemini Models","buckets":[{"id":"gemini-weekly","window":"weekly","remaining_fraction":1,"reset_time":"1970-01-01T00:00:00Z"}]},
		{"name":"Claude/GPT","buckets":[
			{"id":"3p-5h","window":"5h","remaining_fraction":0.54,"reset_time":"2026-12-05T09:00:00Z"},
			{"id":"3p-weekly","window":"weekly","remaining_fraction":0.19,"reset_time":"2026-12-07T09:00:00Z"},
			{"id":"Estranho ID!","window":"mensal","remaining_fraction":0.5},
			{"id":"sem-fracao","window":"weekly"}]}]}}}`)
	windows, err := DecodeUsage(raw, time.Date(2026, 12, 5, 6, 0, 0, 0, time.UTC))
	if err != nil || len(windows) != 4 {
		t.Fatalf("DecodeUsage = %+v, %v", windows, err)
	}
	if windows[0].ResetsInS != nil || *windows[0].Percent != 0 {
		t.Errorf("janela não iniciada deveria vir sem renovação e com 0%%: %+v", windows[0])
	}
	if windows[1].Key != "3p-5h" || *windows[1].Percent != 46 || windows[1].WindowS != 5*3600 || *windows[1].ResetsInS != 3*3600 {
		t.Errorf("3p-5h = %+v", windows[1])
	}
	if windows[3].Key != "estranho-id" || windows[3].WindowS != 0 {
		t.Errorf("chave saneada / janela desconhecida = %+v", windows[3])
	}
}

func TestDecodeConversationIsDiscarded(t *testing.T) {
	for _, raw := range []string{
		`{"num_turns":1,"usage":{"total_tokens":0},"response":"Olá"}`,
		`{"num_turns":0,"usage":{"total_tokens":120},"response":"Olá"}`,
	} {
		if _, err := DecodeUsage([]byte(raw), time.Now()); !errors.Is(err, claude.ErrConversation) {
			t.Errorf("%s: esperava ErrConversation, veio %v", raw, err)
		}
	}
	if _, err := DecodeUsage([]byte(`{"num_turns":0,"response":"?"}`), time.Now()); err == nil {
		t.Error("resposta sem a cota deveria falhar")
	}
}
