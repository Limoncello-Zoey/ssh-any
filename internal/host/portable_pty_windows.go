package host

import (
	"fmt"
	"os"
	"os/exec"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
	"sshany/internal/command"
)

var (
	consoleDLL      = windows.NewLazySystemDLL("kernel32.dll")
	createConsole   = consoleDLL.NewProc("CreatePseudoConsole")
	resizeConsole   = consoleDLL.NewProc("ResizePseudoConsole")
	closeConsole    = consoleDLL.NewProc("ClosePseudoConsole")
	updateAttribute = consoleDLL.NewProc("UpdateProcThreadAttribute")
)

func supportsTerminal() bool {
	return createConsole.Find() == nil && resizeConsole.Find() == nil && closeConsole.Find() == nil
}

func startTerminal(cmd *exec.Cmd, req terminalRequest) (*shellChild, error) {
	rIn, wIn, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer rIn.Close()
	child := &shellChild{stdin: wIn}
	ok := false
	defer func() {
		if !ok {
			child.closePipes()
		}
	}()
	rOut, wOut, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer wOut.Close()
	child.stdout = rOut
	width, height := req.Columns, req.Rows
	if width == 0 {
		width = 80
	}
	if height == 0 {
		height = 24
	}
	var console windows.Handle
	err = windows.CreatePseudoConsole(windows.Coord{X: int16(width), Y: int16(height)}, windows.Handle(rIn.Fd()), windows.Handle(wOut.Fd()), 0, &console)
	if err != nil {
		return nil, fmt.Errorf("create pseudoconsole: %w", err)
	}
	// ConPTY owns its duplicated handles. Do not keep the output writer alive.
	_ = wOut.Close()
	_ = rIn.Close()
	defer func() {
		if !ok {
			child.closePipes()
			windows.ClosePseudoConsole(console)
		}
	}()
	job, err := command.NewJob()
	if err != nil {
		return nil, err
	}
	defer func() {
		if !ok {
			job.Close()
		}
	}()
	proc, err := startInConsole(cmd, console, job)
	if err != nil {
		return nil, err
	}
	child.proc = job
	// Closing the ConPTY input pipe shuts down the console, even with data
	// still queued. SSH input EOF is only a half-close; leave the pipe open
	// until the program exits or the channel is closed.
	child.eof = func() {}
	child.collect = func() exitResult {
		defer windows.CloseHandle(proc)
		var code uint32
		if event, err := windows.WaitForSingleObject(proc, windows.INFINITE); err != nil || event != windows.WAIT_OBJECT_0 || windows.GetExitCodeProcess(proc, &code) != nil {
			return exitResult{code: 255}
		}
		return exitResult{code: code}
	}
	var mu sync.Mutex
	child.resize = func(size terminalSize) error {
		mu.Lock()
		defer mu.Unlock()
		if console == 0 {
			return os.ErrClosed
		}
		if size.Columns > 0 {
			width = size.Columns
		}
		if size.Rows > 0 {
			height = size.Rows
		}
		return windows.ResizePseudoConsole(console, windows.Coord{X: int16(width), Y: int16(height)})
	}
	child.finish = func() {
		mu.Lock()
		handle := console
		console = 0
		mu.Unlock()
		// The output copier remains active while the console flushes its last frame.
		windows.ClosePseudoConsole(handle)
	}
	ok = true
	return child, nil
}

func startInConsole(cmd *exec.Cmd, console windows.Handle, job command.Job) (windows.Handle, error) {
	attrs, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return 0, err
	}
	defer attrs.Delete()
	// Unlike HANDLE_LIST, this attribute takes the HPCON value, not its address.
	result, _, err := updateAttribute.Call(uintptr(unsafe.Pointer(attrs.List())), 0, windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, uintptr(console), unsafe.Sizeof(console), 0, 0)
	if result == 0 {
		return 0, err
	}
	line := windows.ComposeCommandLine(cmd.Args)
	if cmd.SysProcAttr != nil && cmd.SysProcAttr.CmdLine != "" {
		line = cmd.SysProcAttr.CmdLine
	}
	app, err := windows.UTF16PtrFromString(cmd.Path)
	if err != nil {
		return 0, err
	}
	argv, err := windows.UTF16PtrFromString(line)
	if err != nil {
		return 0, err
	}
	if cmd.Dir != "" || cmd.Env != nil {
		return 0, fmt.Errorf("unexpected custom ConPTY environment or working directory")
	}
	si := windows.StartupInfoEx{ProcThreadAttributeList: attrs.List()}
	si.Cb = uint32(unsafe.Sizeof(si))
	// Null standard handles select the new console instead of inherited pipes.
	si.Flags = windows.STARTF_USESTDHANDLES
	var pi windows.ProcessInformation
	err = windows.CreateProcess(app, argv, nil, nil, false, windows.EXTENDED_STARTUPINFO_PRESENT|windows.CREATE_SUSPENDED, nil, nil, &si.StartupInfo, &pi)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(pi.Thread)
	err = job.Assign(pi.Process)
	if err == nil {
		_, err = windows.ResumeThread(pi.Thread)
	}
	if err != nil {
		_ = windows.TerminateProcess(pi.Process, 1)
		_, _ = windows.WaitForSingleObject(pi.Process, windows.INFINITE)
		_ = windows.CloseHandle(pi.Process)
		return 0, err
	}
	return pi.Process, nil
}
