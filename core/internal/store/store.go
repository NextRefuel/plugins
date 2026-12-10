// Package store cuida da pasta ~/.nextrefuel/: estado não secreto, trava entre plugins e
// registro curto. O token da máquina fica no cofre do sistema (secret_*.go).
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"nextrefuel.dev/plugins/core/internal/report"
)

// Dir é a pasta do NextRefuel. NEXTREFUEL_HOME troca a pasta (testes).
func Dir() string {
	if d := os.Getenv("NEXTREFUEL_HOME"); d != "" {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".nextrefuel")
}

// RunDir é a pasta de trabalho das CLIs chamadas pelo núcleo (claude -p, agy -p): fica
// dentro da pasta do NextRefuel, só com acesso do usuário. Na pasta temporária comum, outro
// usuário da máquina podia deixar ali um CLAUDE.md ou uma configuração de projeto que a CLI
// leria como instrução.
func RunDir() (string, error) {
	dir := path("run")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

// Machine é o estado da conexão desta máquina. Nada aqui é secreto.
type Machine struct {
	Server        string    `json:"server"`
	ConnectedAt   time.Time `json:"connected_at"`
	Phones        int       `json:"phones"`         // celulares na conta, segundo o último envio
	PhonesKnown   bool      `json:"phones_known"`   // já houve um envio que informou os celulares
	Code          string    `json:"code,omitempty"` // código de conexão em aberto
	CodeExpiresAt time.Time `json:"code_expires_at,omitempty"`
	CodeCheckedAt time.Time `json:"code_checked_at,omitempty"` // quando o servidor deu ou confirmou o código
	RetryAfter    time.Time `json:"retry_after,omitempty"`     // não esperar o servidor antes disso
	PluginLatest  string    `json:"plugin_latest,omitempty"`   // versão mais nova dos plugins, segundo o último envio
}

// Provider é o estado de leitura de um provedor nesta máquina.
type Provider struct {
	LastReadAt   time.Time    `json:"last_read_at"`
	LastSentAt   time.Time    `json:"last_sent_at,omitempty"`
	LastSent     *report.Sent `json:"last_sent,omitempty"`
	Seq          int64        `json:"seq"`
	Binary       string       `json:"binary,omitempty"` // o claude que respondeu ao /usage por último
	BlockedUntil time.Time    `json:"blocked_until,omitempty"`
	LastError    string       `json:"last_error,omitempty"`
}

// Settings guarda as opções do usuário vistas pelo último gancho, para os comandos rodados
// fora da CLI (show, status, report manual). Não é estado da conexão: Forget não apaga.
type Settings struct {
	// ClaudeTokenTotals espelha a opção token_totals do plugin do Claude Code: somar os
	// tokens por dia lendo os logs de sessão locais. Desligada por padrão.
	ClaudeTokenTotals bool `json:"claude_token_totals"`
}

func path(parts ...string) string { return filepath.Join(append([]string{Dir()}, parts...)...) }

func load(file string, v any) error {
	raw, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, v)
}

// save grava num arquivo temporário e troca de nome, para nunca deixar JSON pela metade.
func save(file string, v any) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return replaceFile(file, raw)
}

func LoadMachine() (Machine, error) {
	var m Machine
	err := load(path("machine.json"), &m)
	return m, err
}

func SaveMachine(m Machine) error { return save(path("machine.json"), m) }

func LoadProvider(name string) Provider {
	var p Provider
	_ = load(path("state", name+".json"), &p)
	return p
}

func SaveProvider(name string, p Provider) error { return save(path("state", name+".json"), p) }

// Once diz se algo que só deve acontecer de tempos em tempos pode acontecer agora, e anota a
// vez (a data de um arquivo vazio em state/). Se não dá para anotar, não acontece: melhor
// calar do que repetir em toda sessão.
func Once(name string, every time.Duration) bool {
	file := path("state", name)
	if st, err := os.Stat(file); err == nil {
		if age := time.Since(st.ModTime()); age >= 0 && age < every {
			return false
		}
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return false
	}
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		return false
	}
	now := time.Now()
	return os.Chtimes(file, now, now) == nil
}

// LoadSettings devolve as opções gravadas; sem arquivo, tudo desligado.
func LoadSettings() Settings {
	var s Settings
	_ = load(path("settings.json"), &s)
	return s
}

func SaveSettings(s Settings) error { return save(path("settings.json"), s) }

// Forget apaga a conexão local: token, estado da máquina e envios anteriores.
func Forget() error {
	errs := []error{DeleteSecret("token")}
	for _, f := range []string{path("machine.json")} {
		if err := os.Remove(f); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	entries, _ := os.ReadDir(path("state"))
	for _, e := range entries {
		os.Remove(path("state", e.Name()))
	}
	return errors.Join(errs...)
}

// Lock é uma trava por arquivo entre processos (dois plugins ou dois ganchos ao mesmo
// tempo). Uma trava com mais de stale é considerada abandonada.
type Lock struct{ file string }

func TryLock(name string, stale time.Duration) (*Lock, bool) {
	file := path(name + ".lock")
	os.MkdirAll(Dir(), 0o700)
	for attempt := 0; attempt < 2; attempt++ {
		f, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			fmt.Fprint(f, os.Getpid())
			f.Close()
			return &Lock{file}, true
		}
		st, statErr := os.Stat(file)
		if statErr != nil || time.Since(st.ModTime()) < stale {
			return nil, false
		}
		os.Remove(file)
	}
	return nil, false
}

func (l *Lock) Release() { os.Remove(l.file) }

// Log grava uma linha no registro, com rotação (5 arquivos de 256 KB). Nunca grava o
// token, conversas ou caminhos de projeto: só o que o núcleo decide escrever.
func Log(format string, args ...any) {
	dir := path("log")
	if os.MkdirAll(dir, 0o700) != nil {
		return
	}
	file := filepath.Join(dir, "core.log")
	if st, err := os.Stat(file); err == nil && st.Size() > 256*1024 {
		for i := 4; i >= 1; i-- {
			os.Rename(fmt.Sprintf("%s.%d", file, i), fmt.Sprintf("%s.%d", file, i+1))
		}
		os.Rename(file, file+".1")
	}
	f, err := os.OpenFile(file, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s\n", time.Now().Format(time.RFC3339), fmt.Sprintf(format, args...))
}
