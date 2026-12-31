package appconf

import (
	"os/exec"
	"syscall"
)

func asNobody(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: nobody, Gid: 100}, Pdeathsig: syscall.SIGKILL}
}
