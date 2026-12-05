//go:build !windows

package gemini

import "os/exec"

func hide(*exec.Cmd) {}
