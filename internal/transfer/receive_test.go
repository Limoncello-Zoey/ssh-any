package transfer

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestVerifiesBeforePublishing(t *testing.T) {
	dir := t.TempDir()
	storage, err := OpenStorage(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer storage.Close()
	payload := []byte{0, 255, '\n', 3}
	for _, tc := range []struct {
		name string
		path string
		hash string
		data []byte
		ok   bool
	}{
		{"valid", "交接 report.bin", fmt.Sprintf("%x", sha256.Sum256(payload)), payload, true},
		{"overwrite", "交接 report.bin", fmt.Sprintf("%x", sha256.Sum256(payload)), payload, false},
		{"hash mismatch", "wrong.bin", fmt.Sprintf("%x", sha256.Sum256([]byte("bad"))), payload, false},
		{"short transfer", "short.bin", fmt.Sprintf("%x", sha256.Sum256(payload)), payload[:1], false},
		{"extra data", "long.bin", fmt.Sprintf("%x", sha256.Sum256(payload)), append(append([]byte{}, payload...), 0), false},
		{"traversal", "../escape.bin", fmt.Sprintf("%x", sha256.Sum256(payload)), payload, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var b bytes.Buffer
			_ = json.NewEncoder(&b).Encode(Header{Path: tc.path, Size: int64(len(payload)), Hash: tc.hash})
			_, _ = b.Write(tc.data)
			reply, err := storage.store(bufio.NewReaderSize(&b, HeaderLimit), func() error { return nil })
			if (err == nil) != tc.ok {
				t.Fatalf("reply %+v: %v", reply, err)
			}
			if tc.ok && (reply.Size != int64(len(payload)) || reply.Hash != tc.hash) {
				t.Fatalf("wrong receipt: %+v", reply)
			}
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 2 || entries[0].Name() != stagingDir || entries[1].Name() != "交接 report.bin" {
				t.Fatalf("unexpected published or staged files: %v %v", entries, err)
			}
			staged, err := os.ReadDir(filepath.Join(dir, stagingDir))
			if err != nil || len(staged) != 1 || staged[0].Name() != lockName {
				t.Fatalf("unexpected staging contents: %v %v", staged, err)
			}
			got, err := os.ReadFile(filepath.Join(dir, "交接 report.bin"))
			if err != nil || !bytes.Equal(got, payload) {
				t.Fatalf("stored bytes %v: %v", got, err)
			}
		})
	}
}

func TestStorageRecoveryHoldsExclusiveLease(t *testing.T) {
	dir := t.TempDir()
	s, err := OpenStorage(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	known := stagingPrefix + "0123456789abcdef0123456789abcdef"
	stageFile := filepath.Join(dir, stagingDir, known)
	keep := []string{filepath.Join(dir, known), filepath.Join(dir, stagingDir, "unrecognized")}
	for _, path := range append(append([]string{}, keep...), stageFile) {
		if err := os.WriteFile(path, []byte("fixture"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if concurrent, err := OpenStorage(dir); err == nil {
		_ = concurrent.Close()
		t.Fatal("concurrent receiver acquired lease")
	}
	if _, err := os.Stat(stageFile); err != nil {
		t.Fatalf("concurrent receiver touched active staging file: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = OpenStorage(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stageFile); !os.IsNotExist(err) || s.Recovered() != 1 {
		t.Fatalf("restart did not recover interrupted staging: count %d err %v", s.Recovered(), err)
	}
	for _, path := range keep {
		if b, err := os.ReadFile(path); err != nil || string(b) != "fixture" {
			t.Fatalf("restart changed an unrelated file: %s %v", b, err)
		}
	}
}
