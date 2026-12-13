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
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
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
			reply, err := store(root, bufio.NewReaderSize(&b, HeaderLimit), func() error { return nil })
			if (err == nil) != tc.ok {
				t.Fatalf("reply %+v: %v", reply, err)
			}
			if tc.ok && (reply.Size != int64(len(payload)) || reply.Hash != tc.hash) {
				t.Fatalf("wrong receipt: %+v", reply)
			}
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 1 || entries[0].Name() != "交接 report.bin" {
				t.Fatalf("unexpected published or staged files: %v %v", entries, err)
			}
			got, err := os.ReadFile(filepath.Join(dir, "交接 report.bin"))
			if err != nil || !bytes.Equal(got, payload) {
				t.Fatalf("stored bytes %v: %v", got, err)
			}
		})
	}
}
