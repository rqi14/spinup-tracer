//go:build !linux

package appconf

import "os/exec"

func asNobody(*exec.Cmd) {}
