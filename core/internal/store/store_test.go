package store

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestSecretRoundTrip(t *testing.T) {
	t.Setenv("NEXTREFUEL_HOME", t.TempDir())
	if err := SaveSecret("teste", "valor-secreto-123"); err != nil {
		t.Fatal(err)
	}
	got, err := LoadSecret("teste")
	if err != nil || got != "valor-secreto-123" {
		t.Fatalf("LoadSecret = %q, %v", got, err)
	}
	// O que fica em disco não pode ser o token em texto. A exceção é a reserva fora do
	// Windows sem cofre (ADR 0003): um arquivo 0600, só do usuário. No Windows não há exceção.
	fallback := path("secret", "teste")
	filepath.Walk(Dir(), func(p string, info os.FileInfo, err error) error {
		if info != nil && !info.IsDir() && runtime.GOOS != "windows" && p == fallback {
			if perm := info.Mode().Perm(); perm != 0o600 {
				t.Errorf("reserva com permissão %o, esperava 600", perm)
			}
			return nil
		}
		if info != nil && !info.IsDir() {
			raw, _ := os.ReadFile(p)
			if strings.Contains(string(raw), "valor-secreto-123") {
				t.Errorf("token em texto em %s", p)
			}
		}
		return nil
	})
	if err := DeleteSecret("teste"); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSecret("teste"); err == nil {
		t.Fatal("segredo continua depois de apagado")
	}
}

func TestLock(t *testing.T) {
	t.Setenv("NEXTREFUEL_HOME", t.TempDir())
	a, ok := TryLock("x", time.Minute)
	if !ok {
		t.Fatal("primeira trava")
	}
	if _, ok := TryLock("x", time.Minute); ok {
		t.Fatal("segunda trava não poderia passar")
	}
	a.Release()
	if b, ok := TryLock("x", time.Minute); !ok {
		t.Fatal("trava liberada")
	} else {
		b.Release()
	}
	// Trava abandonada (processo morto) expira.
	TryLock("y", time.Minute)
	old := time.Now().Add(-time.Hour)
	os.Chtimes(filepath.Join(Dir(), "y.lock"), old, old)
	if _, ok := TryLock("y", time.Minute); !ok {
		t.Fatal("trava abandonada deveria expirar")
	}
}
