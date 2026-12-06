package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// O pedido de código leva o código mostrado antes, se houver; sem ele, o corpo é {}.
func TestPairStartSendsCurrentCode(t *testing.T) {
	var bodies []string
	exp := time.Date(2026, 12, 6, 12, 10, 0, 0, time.UTC)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/pair/start" || r.Header.Get("authorization") != "Bearer t" {
			w.WriteHeader(404)
			return
		}
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		var in struct {
			Code string `json:"code"`
		}
		json.Unmarshal(b, &in)
		code := in.Code
		if code == "" {
			code = "NEW0-0001"
		}
		json.NewEncoder(w).Encode(map[string]any{"code": code, "expires_at": exp})
	}))
	defer srv.Close()
	c := New(srv.URL, "t", "test")

	code, at, err := c.PairStart(context.Background(), "")
	if err != nil || code != "NEW0-0001" || !at.Equal(exp) {
		t.Fatalf("sem código: %q %v %v", code, at, err)
	}
	code, _, err = c.PairStart(context.Background(), "ABCD-EFGH")
	if err != nil || code != "ABCD-EFGH" {
		t.Fatalf("com código: %q %v", code, err)
	}
	if len(bodies) != 2 || bodies[0] != "{}" || bodies[1] != `{"code":"ABCD-EFGH"}` {
		t.Fatalf("corpos: %q", bodies)
	}
}

// Resposta sem código não vira código vazio gravado.
func TestPairStartEmptyCode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{}`)
	}))
	defer srv.Close()
	if _, _, err := New(srv.URL, "t", "test").PairStart(context.Background(), ""); err == nil {
		t.Fatal("esperava erro")
	}
}
