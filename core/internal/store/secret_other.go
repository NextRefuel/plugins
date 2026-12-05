//go:build !windows

package store

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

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
		cmd := exec.Command("secret-tool", "store", "--label=NextRefuel", "service", service, "account", name)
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
		out, err = exec.Command("secret-tool", "lookup", "service", service, "account", name).Output()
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
