//go:build !linux && !windows

package main

import "os/exec"

func configureChild(cmd *exec.Cmd) {}
