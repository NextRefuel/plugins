//go:build !windows

package claude

import "os/exec"

func hide(*exec.Cmd) {}
