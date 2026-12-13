package command

import (
	"os/exec"
	"syscall"
)

func start(cmd *exec.Cmd) (process, error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return process{}, err
	}
	return process{
		kill:  func() { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) },
		close: func() {},
	}, nil
}
