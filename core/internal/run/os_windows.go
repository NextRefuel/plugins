package run

import (
	"os"
	"os/exec"
	"strings"
	"syscall"
	"unsafe"
)

const (
	detachedProcess        = 0x00000008
	createNewProcessGroup  = 0x00000200
	createBreakawayFromJob = 0x01000000
	createNoWindow         = 0x08000000
)

// detach inicia o processo fora do gancho: sem janela, sem herdar a saída (a CLI não
// espera por ele) e, se o sistema deixar, fora do grupo de processos da CLI.
func detach(name string, args ...string) error {
	start := func(flags uint32) error {
		cmd := exec.Command(name, args...)
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: flags}
		if err := cmd.Start(); err != nil {
			return err
		}
		return cmd.Process.Release()
	}
	base := uint32(detachedProcess | createNewProcessGroup | createNoWindow)
	if err := start(base | createBreakawayFromJob); err == nil {
		return nil
	}
	return start(base)
}

var procLocaleName = syscall.NewLazyDLL("kernel32.dll").NewProc("GetUserDefaultLocaleName")

// portuguese diz se o usuário usa português (variáveis do terminal ou idioma do Windows).
func portuguese() bool {
	if l := envLanguage(); l != "" {
		return strings.HasPrefix(l, "pt")
	}
	buf := make([]uint16, 85)
	if r, _, _ := procLocaleName.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf))); r == 0 {
		return false
	}
	return strings.HasPrefix(strings.ToLower(syscall.UTF16ToString(buf)), "pt")
}

func envLanguage() string {
	for _, v := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if l := strings.ToLower(os.Getenv(v)); l != "" && l != "c" && l != "posix" && !strings.HasPrefix(l, "c.") {
			return l
		}
	}
	return ""
}
