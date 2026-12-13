package host

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
)

func shellCommand(raw string, shell bool) (*exec.Cmd, error) {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(system, "cmd.exe")
	if shell {
		return exec.Command(path, "/D"), nil
	}
	cmd := exec.Command(path)
	// cmd /S strips only the outer quotes; the user's command is not argv-escaped.
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `"` + path + `" /D /S /C "` + raw + `"`}
	return cmd, nil
}

func exitSignal(_ *os.ProcessState) string { return "" }

const supportsTerminal = false

func startTerminal(_ *exec.Cmd, _ terminalRequest) (*shellChild, error) {
	return nil, errors.New("ConPTY is not enabled in this preview")
}
