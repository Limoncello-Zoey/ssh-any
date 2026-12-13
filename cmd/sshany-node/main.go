package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/netip"
	"os"
	"os/signal"
	"os/user"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"

	"golang.org/x/crypto/ssh"

	"sshany/internal/command"
	"sshany/internal/discovery"
	"sshany/internal/host"
	"sshany/internal/link"
	"sshany/internal/transfer"
)

type status struct {
	OS         string           `json:"os"`
	Arch       string           `json:"arch"`
	User       string           `json:"user"`
	Hostname   string           `json:"hostname"`
	Executable string           `json:"executable"`
	Elevated   bool             `json:"elevated"`
	Interfaces []link.Interface `json:"interfaces"`
}

func inspect() (status, error) {
	s := status{OS: runtime.GOOS, Arch: runtime.GOARCH}
	u, err := user.Current()
	if err != nil {
		return s, fmt.Errorf("identify user: %w", err)
	}
	s.User = u.Username
	if s.Elevated, err = elevated(); err != nil {
		return s, fmt.Errorf("check privileges: %w", err)
	}
	if s.Hostname, err = os.Hostname(); err != nil {
		return s, err
	}
	if s.Executable, err = os.Executable(); err != nil {
		return s, err
	}
	s.Interfaces, err = link.Snapshot()
	return s, err
}

func run() error {
	statusOnly := flag.Bool("status", false, "print system and interface status as JSON; do not start SSH")
	serve := flag.Bool("serve", false, "start a temporary SSH host after local approval")
	listen := flag.String("listen", "127.0.0.1:0", "specific local IP and port (port 0 chooses a free port)")
	operatorKey := flag.String("operator-key", "", "Ed25519 operator public key (default: resources/keys/operator.pub)")
	approval := flag.String("approve-key", "", "operator fingerprint approved on this device; otherwise prompt")
	lifetime := flag.Duration("lifetime", 30*time.Minute, "maximum time this host may run")
	receiveDir := flag.String("receive-dir", "", "locally approved directory for uploads after SSH acknowledgement")
	commandFile := flag.String("command-file", "", "local JSON catalog of approved verification commands")
	var interfaces []string
	flag.Func("interface", "advertise on this interface when ready (repeatable)", func(name string) error {
		if strings.TrimSpace(name) == "" || slices.Contains(interfaces, name) || len(interfaces) >= 8 {
			return fmt.Errorf("select up to eight distinct interface names")
		}
		interfaces = append(interfaces, name)
		return nil
	})
	discoveryPort := flag.Uint("discovery-port", discovery.Port, "UDP discovery port for selected interfaces")
	flag.Parse()
	if flag.NArg() != 0 {
		return fmt.Errorf("unexpected arguments; see -help")
	}
	if *discoveryPort == 0 || *discoveryPort > 65535 {
		return fmt.Errorf("discovery port out of range")
	}
	if len(interfaces) > 0 && (!*serve || *listen != "127.0.0.1:0") {
		return fmt.Errorf("use -interface with -serve instead of -listen")
	}
	s, err := inspect()
	if err != nil {
		return err
	}
	if *statusOnly {
		if *serve {
			return fmt.Errorf("-status and -serve are mutually exclusive")
		}
		return json.NewEncoder(os.Stdout).Encode(s)
	}
	input := bufio.NewReader(os.Stdin)
	if len(os.Args) == 1 {
		var err error
		interfaces, *receiveDir, *commandFile, err = promptSetup(input, os.Stdout, s)
		if err != nil || len(interfaces) == 0 {
			return err
		}
		*serve = true
	}
	if *serve {
		return runHost(s, *listen, *operatorKey, *approval, *lifetime, interfaces, uint16(*discoveryPort), *receiveDir, *commandFile, input)
	}
	fmt.Println("No SSH service was started. Use -status for system status or -serve for explicit configuration.")
	return nil
}

func runHost(s status, listen, keyPath, approval string, lifetime time.Duration, interfaces []string, discoveryPort uint16, receiveDir, commandFile string, input *bufio.Reader) error {
	if s.Elevated {
		return fmt.Errorf("refusing to start the temporary host with elevated privileges")
	}
	addr, err := netip.ParseAddrPort(listen)
	if err != nil {
		return fmt.Errorf("-listen requires a local IP:port: %w", err)
	}
	if lifetime <= 0 || lifetime > 8*time.Hour {
		return fmt.Errorf("-lifetime must be positive and at most 8h")
	}
	if keyPath == "" {
		root := filepath.Dir(s.Executable)
		if runtime.GOOS == "linux" {
			root = filepath.Join(root, "..", "..")
		}
		keyPath = filepath.Join(root, "resources", "keys", "operator.pub")
	}
	const maxKeyFile = 4096
	info, err := os.Stat(keyPath)
	if err != nil {
		return fmt.Errorf("read operator public key: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() > maxKeyFile {
		return fmt.Errorf("operator key must be a regular public key file no larger than %d bytes", maxKeyFile)
	}
	f, err := os.Open(keyPath)
	if err != nil {
		return err
	}
	keyBytes, err := io.ReadAll(io.LimitReader(f, maxKeyFile+1))
	_ = f.Close()
	if err != nil || len(keyBytes) > maxKeyFile {
		return fmt.Errorf("could not read operator public key")
	}
	operator, err := host.ParseOperatorKey(keyBytes)
	if err != nil {
		return err
	}
	fingerprint := ssh.FingerprintSHA256(operator)
	var commands command.Catalog
	if commandFile != "" {
		commands, err = command.Load(commandFile)
		if err != nil {
			return fmt.Errorf("open approved command catalog: %w", err)
		}
	}
	interactive := approval == ""
	if interactive {
		where := addr.String()
		if len(interfaces) > 0 {
			where = strings.Join(interfaces, ", ")
		}
		if receiveDir != "" {
			fmt.Fprintf(os.Stderr, "This run allows verified uploads under %q.\n", receiveDir)
		}
		if len(commands) != 0 {
			names := make([]string, 0, len(commands))
			for name := range commands {
				names = append(names, name)
			}
			slices.Sort(names)
			fmt.Fprintf(os.Stderr, "This run allows local catalog commands %s from %q.\n", strings.Join(names, ", "), commandFile)
		}
		fmt.Fprintf(os.Stderr, "Temporary SSH on %s, as %s, for up to %s.\nOperator: %s\nCompare it with the operator's public key. Type the full fingerprint to start: ", where, s.User, lifetime, fingerprint)
		line, err := input.ReadString('\n')
		if err != nil {
			return fmt.Errorf("local approval was not provided")
		}
		approval = strings.TrimSpace(line)
	}
	if approval != fingerprint {
		return fmt.Errorf("operator fingerprint not approved; no SSH service started")
	}
	// The remote probe omits the executable path and unrelated local interfaces.
	probe, err := json.Marshal(map[string]any{"os": s.OS, "arch": s.Arch, "user": s.User, "hostname": s.Hostname, "elevated": s.Elevated})
	if err != nil {
		return err
	}
	id, err := host.NewIdentity(operator, append(probe, '\n'))
	if err != nil {
		return fmt.Errorf("start temporary SSH host: %w", err)
	}
	id.SetCommands(commands)
	if receiveDir != "" {
		storage, err := transfer.OpenStorage(receiveDir)
		if err != nil {
			return fmt.Errorf("open approved receive directory: %w", err)
		}
		defer storage.Close()
		id.SetReceiveDirectory(storage)
		if n := storage.Recovered(); n > 0 {
			fmt.Fprintf(os.Stderr, "Removed %d interrupted upload staging file(s).\n", n)
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, lifetime)
	defer cancel()
	if interactive {
		fmt.Fprintln(os.Stderr, "Check the host fingerprint on the operator's screen. Press Enter here to stop.")
		go func() {
			if _, err := input.ReadString('\n'); err == nil {
				cancel()
			}
		}()
	}
	if len(interfaces) > 0 {
		return advertise(ctx, id, s.Hostname, interfaces, discoveryPort, 0)
	}
	srv, err := id.Listen(addr)
	if err != nil {
		return fmt.Errorf("start temporary SSH host: %w", err)
	}
	defer srv.Close()
	if err := json.NewEncoder(os.Stdout).Encode(map[string]string{
		"event": "listening", "address": srv.Addr().String(), "ssh_user": host.User,
		"host_fingerprint": ssh.FingerprintSHA256(srv.HostKey()), "nonce": id.Nonce(),
	}); err != nil {
		return err
	}
	return srv.Serve(ctx)
}

func main() {
	err := run()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	if err != nil && runtime.GOOS == "windows" && len(os.Args) == 1 {
		if s, statErr := os.Stdin.Stat(); statErr == nil && s.Mode()&os.ModeCharDevice != 0 {
			fmt.Print("Press Enter to close...")
			_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
		}
	}
	if err != nil {
		os.Exit(1)
	}
}
