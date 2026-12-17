package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"sshany/internal/operator"
)

func main() {
	usb := flag.String("usb", "", "USB directory (default: usb beside init-keys)")
	skill := flag.Bool("install-skill", false, "also install the controller and Codex skill for this user")
	windows := flag.Bool("wsl-windows", false, "prepare with Windows keys and install the Windows controller in WSL")
	flag.Parse()
	if flag.NArg() != 0 || (*windows && (runtime.GOOS != "linux" || !*skill || *usb != "")) {
		flag.Usage()
		os.Exit(2)
	}
	err := initialize(*usb, *skill, *windows)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func initialize(usb string, skill, windows bool) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	root := filepath.Dir(filepath.Dir(exe))
	if usb == "" {
		usb = filepath.Join(root, "usb")
	}
	if windows {
		cmd := exec.Command(filepath.Join(root, "init-keys", "init-Windows-x64.exe"))
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("Windows setup (run in WSL on a Windows drive): %w", err)
		}
	} else {
		fingerprint, err := operator.Init(home, usb)
		if err != nil {
			return err
		}
		fmt.Printf("Operator: %s\nPrivate key stays here: %s\nPublic key: %s\n", fingerprint, operator.PrivatePath(home), operator.PublicPath(usb))
	}
	if skill {
		path, err := installSkill(root, home, windows)
		if err != nil {
			return fmt.Errorf("USB ready, but Skill installation failed: %w", err)
		}
		fmt.Println("Codex Skill:", path)
		fmt.Println("Ready. Copy only the usb folder to your USB drive.")
	}
	return nil
}
