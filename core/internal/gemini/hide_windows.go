package gemini

import (
	"os/exec"
	"syscall"
)

const createNoWindow = 0x08000000

// hide impede que o processo filho abra uma janela de console no Windows.
func hide(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}
