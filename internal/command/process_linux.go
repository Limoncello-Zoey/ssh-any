package command

import (
	"os/exec"
	"syscall"
)

func start(cmd *exec.Cmd) (process, error) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	if !cmd.SysProcAttr.Setsid {
		cmd.SysProcAttr.Setpgid = true
	}
	if err := cmd.Start(); err != nil {
		return process{}, err
	}
	return process{
		kill:  func() { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) },
		close: func() {},
		signal: func(name string) bool {
			var sig syscall.Signal
			switch name {
			case "HUP":
				sig = syscall.SIGHUP
			case "INT":
				sig = syscall.SIGINT
			case "QUIT":
				sig = syscall.SIGQUIT
			case "KILL":
				sig = syscall.SIGKILL
			case "TERM":
				sig = syscall.SIGTERM
			default:
				return false
			}
			return syscall.Kill(-cmd.Process.Pid, sig) == nil
		},
	}, nil
}
