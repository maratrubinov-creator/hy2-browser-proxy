package main

import (
	"os/exec"
	"syscall"
)

// Also: if the host dies abruptly (SIGKILL, crash) the kernel kills the core too.
// Pdeathsig is tied to the OS thread that forked the child, so main() pins
// itself to its thread (see init in main.go).
func configureChild(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
}
