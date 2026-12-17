package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"sshany/internal/operator"
)

func main() {
	usb := flag.String("usb", "", "USB directory (default: usb beside init-keys)")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	err := initialize(*usb)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func initialize(usb string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	if usb == "" {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		usb = filepath.Join(filepath.Dir(exe), "..", "usb")
	}
	fingerprint, err := operator.Init(home, usb)
	if err != nil {
		return err
	}
	fmt.Printf("Operator: %s\nPrivate key stays here: %s\nPublic key: %s\n", fingerprint, operator.PrivatePath(home), operator.PublicPath(usb))
	return nil
}
