// Package operator provisions the controller identity and exports only its public key.
package operator

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/crypto/ssh"
)

func PrivatePath(home string) string { return filepath.Join(home, ".ssh-any", "operator") }
func PublicPath(usb string) string   { return filepath.Join(usb, "resources", "keys", "operator.pub") }

func CreatePrivateDirectory(dir string) error {
	if err := makePrivateDir(dir); err != nil {
		return err
	}
	return checkPrivate(dir, true)
}

func CheckPrivateDirectory(dir string) error { return checkPrivate(dir, true) }
func CheckPrivateFile(path string) error     { return checkPrivate(path, false) }

func Init(home, usb string) (string, error) {
	private := PrivatePath(home)
	dir := filepath.Dir(private)
	if err := makePrivateDir(dir); err != nil && !errors.Is(err, os.ErrExist) {
		return "", err
	}
	if err := checkPrivate(dir, true); err != nil {
		return "", err
	}
	signer, err := Load(home)
	if errors.Is(err, os.ErrNotExist) {
		if err = createPrivate(private); err != nil && !errors.Is(err, os.ErrExist) {
			return "", err
		}
		signer, err = Load(home)
	}
	if err != nil {
		return "", err
	}
	public := PublicPath(usb)
	if err := os.MkdirAll(filepath.Dir(public), 0755); err != nil {
		return "", err
	}
	if err := exportPublic(public, signer.PublicKey()); err != nil {
		return "", err
	}
	return ssh.FingerprintSHA256(signer.PublicKey()), nil
}

func Load(home string) (ssh.Signer, error) {
	path := PrivatePath(home)
	if err := checkPrivate(filepath.Dir(path), true); err != nil {
		return nil, err
	}
	if err := checkPrivate(path, false); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	signer, err := ssh.ParsePrivateKey(data)
	if err != nil {
		return nil, fmt.Errorf("read controller key: %w", err)
	}
	if signer.PublicKey().Type() != ssh.KeyAlgoED25519 {
		return nil, errors.New("controller private key must be Ed25519")
	}
	return signer, nil
}

func createPrivate(path string) error {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	block, err := ssh.MarshalPrivateKey(key, "SSH-Any operator")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".operator-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err := writeAndClose(f, pem.EncodeToMemory(block)); err != nil {
		return err
	}
	// Publish a complete private key without replacing a concurrent initializer's key.
	return os.Link(f.Name(), path)
}

func exportPublic(path string, key ssh.PublicKey) error {
	data := ssh.MarshalAuthorizedKey(key)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if errors.Is(err, os.ErrExist) {
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("not a regular public key file: %s", path)
		}
		old, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !bytes.Equal(bytes.TrimSpace(old), bytes.TrimSpace(data)) {
			return fmt.Errorf("refusing to replace existing public key: %s", path)
		}
		return nil
	}
	if err != nil {
		return err
	}
	if err := writeAndClose(f, data); err != nil {
		_ = os.Remove(path)
		return err
	}
	return nil
}

func writeAndClose(f *os.File, data []byte) error {
	_, err := f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	return errors.Join(err, f.Close())
}
