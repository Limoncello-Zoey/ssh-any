package host

import (
	"encoding/binary"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"

	"golang.org/x/crypto/ssh"
	"sshany/internal/command"
)

func servePortable(ch ssh.Channel, requests <-chan *ssh.Request) {
	var term *terminalRequest
	for req := range requests {
		if req.Type == "pty-req" {
			var proposal terminalRequest
			valid := supportsTerminal() && term == nil && ssh.Unmarshal(req.Payload, &proposal) == nil && proposal.valid()
			if valid {
				term = &proposal
			}
			_ = req.Reply(valid, nil)
			continue
		}
		var msg struct{ Command string }
		isShell := req.Type == "shell" && len(req.Payload) == 0
		isExec := req.Type == "exec" && ssh.Unmarshal(req.Payload, &msg) == nil && !strings.ContainsRune(msg.Command, 0)
		if !isShell && !isExec {
			_ = req.Reply(false, nil)
			continue
		}
		cmd, err := shellCommand(msg.Command, isShell)
		if err != nil {
			_ = req.Reply(false, nil)
			return
		}
		var child *shellChild
		if term == nil {
			child, err = startPiped(cmd)
		} else {
			child, err = startTerminal(cmd, *term)
		}
		if err != nil {
			_ = req.Reply(false, nil)
			return
		}
		if err := req.Reply(true, nil); err != nil {
			child.kill()
			child.closePipes()
			_ = child.wait()
			return
		}
		child.serve(ch, requests)
		return
	}
}

type terminalSize struct{ Columns, Rows, Width, Height uint32 }

func (s terminalSize) valid() bool {
	return s.Columns <= 32767 && s.Rows <= 32767 && s.Width <= 65535 && s.Height <= 65535
}

type terminalRequest struct {
	Name                         string
	Columns, Rows, Width, Height uint32
	Modes                        string
}

func (r terminalRequest) size() terminalSize {
	return terminalSize{r.Columns, r.Rows, r.Width, r.Height}
}

func (r terminalRequest) valid() bool {
	if !r.size().valid() || len(r.Name) > 64 || len(r.Modes) > 1024 {
		return false
	}
	for _, c := range r.Name {
		if c < 33 || c > 126 || c == '/' || c == '\\' {
			return false
		}
	}
	return parseTerminalModes(r.Modes, func(byte, uint32) {})
}

func parseTerminalModes(modes string, apply func(byte, uint32)) bool {
	for len(modes) != 0 {
		op := modes[0]
		if op == 0 || op >= 160 {
			return true
		}
		if len(modes) < 5 {
			return false
		}
		apply(op, binary.BigEndian.Uint32([]byte(modes[1:5])))
		modes = modes[5:]
	}
	return false
}

type shellChild struct {
	collect func() exitResult
	proc    childProcess
	stdin   *os.File
	stdout  *os.File
	stderr  *os.File
	resize  func(terminalSize) error
	eof     func()
	finish  func()
	mu      sync.Mutex
	exited  bool
}

type childProcess interface {
	Kill()
	Close()
	Signal(string) bool
}

type exitResult struct {
	code   uint32
	signal string
}

func collectCmd(cmd *exec.Cmd) func() exitResult {
	return func() exitResult {
		_ = cmd.Wait()
		state := cmd.ProcessState
		if state != nil && state.ExitCode() >= 0 {
			return exitResult{code: uint32(state.ExitCode())}
		}
		return exitResult{code: 255, signal: exitSignal(state)}
	}
}

func startPiped(cmd *exec.Cmd) (*shellChild, error) {
	// Child-side *os.Files keep Wait independent of SSH I/O goroutines.
	rIn, wIn, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer rIn.Close()
	child := &shellChild{collect: collectCmd(cmd), stdin: wIn}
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
	rErr, wErr, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer wErr.Close()
	child.stderr = rErr
	cmd.Stdin, cmd.Stdout, cmd.Stderr = rIn, wOut, wErr
	child.proc, err = command.StartManaged(cmd)
	ok = err == nil
	return child, err
}

func (p *shellChild) closePipes() {
	for _, file := range []*os.File{p.stdin, p.stdout, p.stderr} {
		if file != nil {
			_ = file.Close()
		}
	}
}

func (p *shellChild) kill() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.exited {
		p.proc.Kill()
	}
}

func (p *shellChild) signal(name string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return !p.exited && p.proc.Signal(name)
}

func (p *shellChild) wait() exitResult {
	result := p.collect()
	p.mu.Lock()
	p.proc.Kill() // Reap remaining group/job members even if the shell exited normally.
	p.proc.Close()
	p.exited = true
	p.mu.Unlock()
	if p.finish != nil {
		p.finish()
	}
	return result
}

func (p *shellChild) serve(ch ssh.Channel, requests <-chan *ssh.Request) {
	defer p.closePipes()
	go func() {
		_, _ = io.Copy(p.stdin, ch)
		if p.eof != nil {
			p.eof()
		} else {
			_ = p.stdin.Close()
		}
	}()
	var output sync.WaitGroup
	output.Go(func() { _, _ = io.Copy(ch, p.stdout) })
	if p.stderr != nil {
		output.Go(func() { _, _ = io.Copy(ch.Stderr(), p.stderr) })
	}
	done := make(chan exitResult, 1)
	go func() {
		state := p.wait()
		output.Wait()
		done <- state
	}()
	for {
		select {
		case state := <-done:
			sendExit(ch, state)
			return
		case r, ok := <-requests:
			if !ok {
				p.kill()
				p.closePipes()
				<-done
				return
			}
			accepted := false
			switch r.Type {
			case "signal":
				var msg struct{ Name string }
				accepted = ssh.Unmarshal(r.Payload, &msg) == nil && p.signal(msg.Name)
			case "window-change":
				var size terminalSize
				accepted = p.resize != nil && ssh.Unmarshal(r.Payload, &size) == nil && size.valid() && p.resize(size) == nil
			}
			_ = r.Reply(accepted, nil)
		}
	}
}

func sendExit(ch ssh.Channel, result exitResult) {
	if result.signal != "" {
		_, _ = ch.SendRequest("exit-signal", false, ssh.Marshal(struct {
			Name     string
			Core     bool
			Message  string
			Language string
		}{Name: result.signal}))
		return
	}
	_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Code uint32 }{result.code}))
}
