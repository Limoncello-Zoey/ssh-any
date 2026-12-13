package operator

import (
	"bytes"
	"os"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestInitDoesNotReplaceExistingKeys(t *testing.T) {
	home, usb := t.TempDir(), t.TempDir()
	fingerprint, err := Init(home, usb)
	if err != nil {
		t.Fatal(err)
	}
	read := func(path string) []byte {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	private := read(PrivatePath(home))
	public := read(PublicPath(usb))
	key, _, _, _, err := ssh.ParseAuthorizedKey(public)
	if err != nil || ssh.FingerprintSHA256(key) != fingerprint {
		t.Fatalf("exported key does not match initializer output: %v", err)
	}
	if second, err := Init(home, usb); err != nil || fingerprint != second {
		t.Fatalf("second initialization: %q, %v", second, err)
	}
	if !bytes.Equal(private, read(PrivatePath(home))) || !bytes.Equal(public, read(PublicPath(usb))) {
		t.Fatal("repeat initialization replaced key material")
	}
	if _, err := Init(t.TempDir(), usb); err == nil || !bytes.Equal(public, read(PublicPath(usb))) {
		t.Fatal("initializer allowed replacement by another identity")
	}
}

func TestInitDoesNotReplaceInvalidPrivateKey(t *testing.T) {
	home, usb := t.TempDir(), t.TempDir()
	if _, err := Init(home, usb); err != nil {
		t.Fatal(err)
	}
	path := PrivatePath(home)
	data := []byte("invalid private key")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Init(home, usb); err == nil {
		t.Fatal("initializer accepted an invalid private key")
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, data) {
		t.Fatal("initializer replaced invalid private key")
	}
}
