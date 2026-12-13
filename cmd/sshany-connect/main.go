package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/netip"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"sshany/internal/operator"
	"sshany/internal/portablecontrol"
	"sshany/internal/portablelan"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	home, err := os.UserHomeDir()
	var code int
	if err == nil {
		code, err = execute(ctx, home, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		code = 255
	}
	os.Exit(code)
}

func execute(ctx context.Context, home string, args []string, in io.Reader, out, stderr io.Writer) (int, error) {
	if len(args) == 0 {
		return 0, errors.New("usage: sshany-connect <discover|connect|status|rediscover|disconnect|run>")
	}
	action := args[0]
	flags := flag.NewFlagSet(action, flag.ContinueOnError)
	flags.SetOutput(stderr)
	req := portablecontrol.Request{Action: action}
	var address, pin, linkMode string
	var wait time.Duration
	var stdin bool
	switch action {
	case "connect", "_broker":
		flags.StringVar(&address, "address", "", "diagnostic override: IP:port (IPv6 must use brackets)")
		flags.StringVar(&pin, "fingerprint", "", "SHA256 fingerprint displayed on the controlled device")
		flags.StringVar(&linkMode, "link", "auto", "auto, wired or wireless")
		flags.DurationVar(&wait, "wait", portablecontrol.DefaultWait, "time to wait for the approved host")
	case "discover":
		flags.StringVar(&linkMode, "link", "auto", "auto, wired or wireless")
		flags.DurationVar(&wait, "wait", 2*portablecontrol.ScanWindow, "observation time")
	case "rediscover":
		flags.StringVar(&address, "address", "", "diagnostic override: new endpoint of the approved run")
		flags.DurationVar(&wait, "wait", portablecontrol.DefaultWait, "time to wait for the same approved run")
	case "run":
		flags.BoolVar(&stdin, "stdin", false, "send up to 1 MiB of standard input")
	case "status", "disconnect":
	default:
		return 0, fmt.Errorf("unknown operation %q", action)
	}
	if err := flags.Parse(args[1:]); err != nil {
		return 0, err
	}
	if action != "run" && flags.NArg() != 0 {
		return 0, errors.New("unexpected arguments")
	}
	mode := portablelan.Auto
	if linkMode != "" {
		var err error
		mode, err = portablelan.ParseMode(linkMode)
		if err != nil {
			return 0, err
		}
	} else if action == "connect" || action == "discover" || action == "_broker" {
		return 0, errors.New("link mode cannot be empty")
	}
	if address != "" {
		var err error
		req.Address, err = netip.ParseAddrPort(address)
		if err != nil || req.Address.Port() == 0 {
			return 0, errors.New("provide a concrete -address IP:port")
		}
	}
	if req.Address.IsValid() && mode != portablelan.Auto {
		return 0, errors.New("-address cannot be combined with a required link type")
	}
	if (action == "connect" || action == "_broker" || action == "discover" || action == "rediscover") && (wait < time.Second || wait > time.Minute) {
		return 0, errors.New("-wait must be between 1s and 1m")
	}
	req.Wait = wait
	dir := portablecontrol.Directory(home)
	switch action {
	case "discover":
		ctx, cancel := context.WithTimeout(ctx, wait)
		defer cancel()
		return 0, json.NewEncoder(out).Encode(portablelan.Discover(ctx, mode))
	case "_broker":
		err := portablecontrol.Serve(ctx, home, req.Address, mode, wait, pin, func() error {
			_, err := fmt.Fprintln(out, "ready")
			return err
		})
		if err != nil {
			_, _ = fmt.Fprintln(out, err)
		}
		return 0, errors.Join(err, os.RemoveAll(dir))
	case "connect":
		if err := portablecontrol.CheckFingerprint(pin); err != nil {
			return 0, err
		}
		if err := start(ctx, home, req.Address, mode, wait, pin); err != nil {
			return 0, err
		}
		req.Action = "status"
	case "run":
		if flags.NArg() != 1 {
			return 0, errors.New("pass the entire remote command as one argument after --")
		}
		req.Command = flags.Arg(0)
		if stdin {
			const max = 1 << 20
			input, err := io.ReadAll(io.LimitReader(in, max+1))
			if err != nil {
				return 0, err
			}
			if len(input) > max {
				return 0, errors.New("standard input exceeds 1 MiB")
			}
			req.Input = input
		}
	case "status", "disconnect":
		if _, err := os.Lstat(dir); errors.Is(err, os.ErrNotExist) {
			return 0, json.NewEncoder(out).Encode(portablecontrol.Status{})
		}
	}
	if action != "run" {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, max(wait, portablecontrol.ProbeTimeout)+4*time.Second)
		defer cancel()
	}
	var code int
	err := portablecontrol.Call(ctx, home, req, func(frame portablecontrol.Frame) error {
		if frame.Status != nil {
			return json.NewEncoder(out).Encode(frame.Status)
		}
		if frame.Exit != nil {
			code = *frame.Exit
			return nil
		}
		if frame.Stream == "stdout" {
			_, err := out.Write(frame.Data)
			return err
		}
		if frame.Stream == "stderr" {
			_, err := stderr.Write(frame.Data)
			return err
		}
		return errors.New("unknown result frame")
	})
	if action == "disconnect" && err == nil {
		for {
			if _, e := os.Lstat(dir); errors.Is(e, os.ErrNotExist) {
				break
			}
			select {
			case <-ctx.Done():
				return 0, errors.New("controller did not clear its session files in time")
			case <-time.After(20 * time.Millisecond):
			}
		}
	}
	return code, err
}

func start(ctx context.Context, home string, address netip.AddrPort, mode portablelan.Mode, wait time.Duration, pin string) error {
	dir := portablecontrol.Directory(home)
	if err := operator.CheckPrivateDirectory(filepath.Dir(dir)); err != nil {
		return fmt.Errorf("initialize the operator key first: %w", err)
	}
	if err := operator.CreatePrivateDirectory(dir); err != nil {
		if errors.Is(err, os.ErrExist) {
			return errors.New("a session already exists; use status, rediscover, or disconnect")
		}
		return err
	}
	ready := false
	defer func() {
		if !ready {
			_ = os.RemoveAll(dir)
		}
	}()
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	args := []string{"_broker", "-link", string(mode), "-wait", wait.String(), "-fingerprint", pin}
	if address.IsValid() {
		args = append(args, "-address", address.String())
	}
	cmd := exec.Command(exe, args...)
	detach(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	defer stdout.Close()
	if err := cmd.Start(); err != nil {
		return err
	}
	first := make(chan string, 1)
	go func() {
		s := bufio.NewScanner(stdout)
		_ = s.Scan()
		first <- s.Text()
	}()
	ctx, cancel := context.WithTimeout(ctx, wait+3*time.Second)
	defer cancel()
	select {
	case msg := <-first:
		if msg == "ready" {
			ready = true
			_ = cmd.Process.Release()
			return nil
		}
		_ = cmd.Wait()
		if msg == "" {
			return errors.New("controller exited before startup")
		}
		return errors.New(msg)
	case <-ctx.Done():
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return ctx.Err()
	}
}
