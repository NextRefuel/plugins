//go:build !windows

package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// secretTimeout: o secret-tool espera o chaveiro destravar; numa sessão sem tela (SSH,
// cron) isso não acontece e o gancho ficaria parado. Passado o prazo, vale o arquivo 0600.
const secretTimeout = 3 * time.Second

func secretTool(args ...string) *exec.Cmd {
	ctx, cancel := context.WithTimeout(context.Background(), secretTimeout)
	cmd := exec.CommandContext(ctx, "secret-tool", args...)
	cmd.Cancel = func() error { cancel(); return cmd.Process.Kill() }
	time.AfterFunc(secretTimeout+time.Second, cancel)
	return cmd
}

// macOS: Keychain pelo `security -i`, que lê os comandos da entrada padrão (o token não
// aparece na lista de processos). Linux: libsecret pelo `secret-tool`; sem ele, um
// arquivo 0600 como reserva (ADR 0003).

const service = "nextrefuel"

func SaveSecret(name, value string) error {
	switch {
	case runtime.GOOS == "darwin":
		cmd := exec.Command("security", "-i")
		cmd.Stdin = strings.NewReader(fmt.Sprintf("add-generic-password -U -s %s -a %s -w %s\n", service, name, value))
		return cmd.Run()
	case hasSecretTool():
		cmd := secretTool("store", "--label=NextRefuel", "service", service, "account", name)
		cmd.Stdin = strings.NewReader(value)
		if cmd.Run() == nil {
			return nil
		}
	}
	return writePrivate(path("secret", name), []byte(value))
}

func LoadSecret(name string) (string, error) {
	var out []byte
	var err error
	switch {
	case runtime.GOOS == "darwin":
		out, err = exec.Command("security", "find-generic-password", "-s", service, "-a", name, "-w").Output()
	case hasSecretTool():
		out, err = secretTool("lookup", "service", service, "account", name).Output()
		if err != nil || len(out) == 0 {
			out, err = os.ReadFile(path("secret", name))
		}
	default:
		out, err = os.ReadFile(path("secret", name))
	}
	if err == nil && len(strings.TrimSpace(string(out))) == 0 {
		err = errors.New("vazio")
	}
	return strings.TrimSpace(string(out)), err
}

func DeleteSecret(name string) error {
	switch {
	case runtime.GOOS == "darwin":
		exec.Command("security", "delete-generic-password", "-s", service, "-a", name).Run()
	case hasSecretTool():
		exec.Command("secret-tool", "clear", "service", service, "account", name).Run()
	}
	err := os.Remove(path("secret", name))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func hasSecretTool() bool {
	_, err := exec.LookPath("secret-tool")
	return err == nil
}
