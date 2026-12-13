package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/netip"
	"os"
	"os/signal"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"golang.org/x/crypto/ssh"

	"sshany/internal/host"
	"sshany/internal/operator"
	"sshany/internal/portablelan"
)

func main() {
	listen := flag.String("listen", "", "diagnostic override: concrete local IP and port to bind without discovery")
	linkMode := flag.String("link", "auto", "allowed connection mode: auto, wired, wireless")
	flag.Parse()
	mode, err := portablelan.ParseMode(*linkMode)
	var address netip.AddrPort
	if err == nil && *listen != "" {
		address, err = netip.ParseAddrPort(*listen)
		if mode != portablelan.Auto {
			err = errors.New("-listen and explicit -link cannot be combined")
		}
	}
	if err != nil || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := start(ctx, address, mode); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func start(ctx context.Context, address netip.AddrPort, mode portablelan.Mode) error {
	account, err := user.Current()
	if err != nil {
		return err
	}
	if err := verifyAccount(); err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	usb := filepath.Join(filepath.Dir(exe), "..")
	if address.IsValid() {
		return serve(ctx, os.Stdin, os.Stdout, usb, account.Username, address)
	}
	id, err := approve(ctx, os.Stdin, os.Stdout, usb, account.Username)
	if err != nil {
		return err
	}
	if id == nil {
		_, err = fmt.Fprintln(os.Stdout, "Not authorized; no service started.")
		return err
	}
	if ctx.Err() != nil {
		return nil
	}
	name, _ := os.Hostname()
	_, _ = fmt.Fprintf(os.Stdout, "Authorized on %s links. Close this program to revoke access.\n", mode)
	return portablelan.Serve(ctx, id, name, mode, os.Stdout)
}

func approve(ctx context.Context, in io.Reader, out io.Writer, usb, account string) (*host.Identity, error) {
	data, err := os.ReadFile(operator.PublicPath(usb))
	if err != nil {
		return nil, fmt.Errorf("read operator public key from USB: %w", err)
	}
	key, err := host.ParseOperatorKey(data)
	if err != nil {
		return nil, err
	}
	identity, err := host.NewPortableIdentity(key, account, runtime.GOOS)
	if err != nil {
		return nil, err
	}
	if _, err := fmt.Fprintf(out, "Account: %q\nOperator: %s\nHost key: %s\nScope: unrestricted SSH commands with this account's permissions for this run.\nType yes to authorize; anything else exits: ",
		account, ssh.FingerprintSHA256(key), ssh.FingerprintSHA256(identity.HostKey())); err != nil {
		return nil, err
	}
	type answer struct {
		yes bool
		err error
	}
	reply := make(chan answer, 1)
	go func() {
		scanner := bufio.NewScanner(in)
		yes := scanner.Scan() && strings.TrimSpace(scanner.Text()) == "yes"
		reply <- answer{yes, scanner.Err()}
	}()
	select {
	case <-ctx.Done():
		return nil, nil
	case a := <-reply:
		if !a.yes || a.err != nil {
			return nil, a.err
		}
	}
	return identity, nil
}

func serve(ctx context.Context, in io.Reader, out io.Writer, usb, account string, address netip.AddrPort) error {
	id, err := approve(ctx, in, out, usb, account)
	if err != nil {
		return err
	}
	if id == nil {
		_, err := fmt.Fprintln(out, "Not authorized; no service started.")
		return err
	}
	if ctx.Err() != nil {
		return nil
	}
	s, err := id.Listen(address)
	if err != nil {
		return err
	}
	defer s.Close()
	if _, err := fmt.Fprintf(out, "Authorized: %s@%s\nClose this program to revoke access.\n", host.PortableUser, s.Addr()); err != nil {
		return err
	}
	return s.Serve(ctx)
}

var errElevated = errors.New("run SSH-Any as a non-elevated account")
