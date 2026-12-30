//go:build !windows

package ipc

import "os/exec"

func HideWindow(cmd *exec.Cmd) {}
