package server

import "testing"

func TestCleanName(t *testing.T) {
	cases := map[string]string{
		"POCO X3 Pro":                          "POCO X3 Pro",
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
		"https://api.exemplo.dev":      true,
		"http://127.0.0.1:8787":        true,
		"http://localhost:8787":        true,
		"http://[::1]:8787":            true,
		"http://api.exemplo.dev":       false,
		"https://user:pw@exemplo.dev":  false,
		"ftp://exemplo.dev":            false,
		"exemplo.dev":                  false,
		"http://localhost.exemplo.dev": false,
	} {
		if Safe(raw) != want {
			t.Errorf("Safe(%q) deveria ser %v", raw, want)
		}
	}
	t.Setenv("NEXTREFUEL_SERVER", "http://atacante.exemplo")
	if URL("") != Default {
		t.Error("endereço http de fora deveria ser ignorado")
	}
}
