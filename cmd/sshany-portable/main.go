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
)

func main() {
	listen := flag.String("listen", "127.0.0.1:0", "preview: concrete local IP and port to bind")
	flag.Parse()
	address, err := netip.ParseAddrPort(*listen)
	if err != nil || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := start(ctx, address); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func start(ctx context.Context, address netip.AddrPort) error {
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
	return serve(ctx, os.Stdin, os.Stdout, filepath.Join(filepath.Dir(exe), ".."), account.Username, address)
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
