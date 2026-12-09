package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCleanName(t *testing.T) {
	cases := map[string]string{
		"POCO X3 Pro":                           "POCO X3 Pro",
		"\x1b[31mIgnore\a `rm -rf` **já**\nfim": "31mIgnore rm -rf já fim",
		"a|b<c>d":                               "a b c d",
		"   ":                                   "",
		"iPhone de Ana (2)":                     "iPhone de Ana (2)",
	}
	for in, want := range cases {
		if got := CleanName(in); got != want {
			t.Errorf("CleanName(%q) = %q, esperava %q", in, got, want)
		}
	}
	if got := []rune(CleanName(string(make([]byte, 0)) + "abcdefghij abcdefghij abcdefghij abcdefghij abcdefghij")); len(got) > 40 {
		t.Errorf("nome com %d caracteres", len(got))
	}
}

func TestSafeURL(t *testing.T) {
	for raw, want := range map[string]bool{
		Default: true,
		"https://nextrefuel-api-dev.henrique-messiasit.workers.dev": true,
		"https://nextrefuel-api-hml.henrique-messiasit.workers.dev": true,
		Default + ".exemplo.dev":                                    false,
		Default + ":8443":                                           false,
		Default + "/x":                                              false,
		"https://outro.workers.dev":                                 false,
		"https://api.nextrefuel.dev":                                false, // entra depois da compra do domínio
		"https://localhost:8787":                                    false,
		"http://127.0.0.1:8787":                                     true,
		"http://localhost:8787":                                     true,
		"http://[::1]:8787":                                         true,
		"http://api.exemplo.dev":                                    false,
		"https://user:pw@exemplo.dev":                               false,
		"ftp://exemplo.dev":                                         false,
		"exemplo.dev":                                               false,
		"http://localhost.exemplo.dev":                              false,
	} {
		if Safe(raw) != want {
			t.Errorf("Safe(%q) deveria ser %v", raw, want)
		}
	}
	t.Setenv("NEXTREFUEL_SERVER", "http://atacante.exemplo")
	if URL("") != Default {
		t.Error("endereço http de fora deveria ser ignorado")
	}
	t.Setenv("NEXTREFUEL_SERVER", "https://atacante.exemplo")
	if URL("") != Default {
		t.Error("endereço https desconhecido deveria ser ignorado")
	}
	t.Setenv("NEXTREFUEL_SERVER", "")
	if URL("https://atacante.exemplo") != Default {
		t.Error("endereço desconhecido gravado na conexão deveria ser ignorado")
	}
	if dev := "https://nextrefuel-api-dev.henrique-messiasit.workers.dev"; URL(dev) != dev {
		t.Error("o servidor de DEV gravado na conexão deveria valer")
	}
}

// Um redirecionamento não é seguido: o token não pode sair do servidor conhecido.
func TestNoRedirect(t *testing.T) {
	hit := false
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hit = true }))
	defer other.Close()
	srv := httptest.NewServer(http.RedirectHandler(other.URL, http.StatusTemporaryRedirect))
	defer srv.Close()
	if _, err := New(srv.URL, "segredo", "teste").Report(context.Background(), []byte("{}")); err == nil {
		t.Error("redirecionamento deveria virar erro")
	}
	if hit {
		t.Error("o cliente seguiu o redirecionamento")
	}
}
