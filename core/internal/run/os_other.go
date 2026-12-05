//go:build !windows

package run

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
)

// detach inicia o processo numa sessão nova, sem herdar a saída: a CLI não espera por ele.
func detach(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func portuguese() bool {
	if l := envLanguage(); l != "" {
		return strings.HasPrefix(l, "pt")
	}
	if runtime.GOOS == "darwin" {
		out, _ := exec.Command("defaults", "read", "-g", "AppleLocale").Output()
		return strings.HasPrefix(strings.ToLower(string(out)), "pt")
	}
	return false
}

func envLanguage() string {
	for _, v := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if l := strings.ToLower(os.Getenv(v)); l != "" && l != "c" && l != "posix" && !strings.HasPrefix(l, "c.") {
			return l
		}
	}
	return ""
}
