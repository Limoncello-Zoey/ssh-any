package transfer

import (
	"bufio"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func (s *Storage) Receive(stream io.ReadWriter) error {
	r := bufio.NewReaderSize(stream, HeaderLimit)
	w := json.NewEncoder(stream)
	reply, err := s.store(r, func() error { return w.Encode(Reply{Ready: true}) })
	if err != nil {
		_ = w.Encode(Reply{Error: err.Error()})
		return err
	}
	return w.Encode(reply)
}

func (s *Storage) store(r *bufio.Reader, ready func() error) (Reply, error) {
	var h Header
	if err := ReadJSON(r, &h); err != nil {
		return Reply{}, err
	}
	dest, err := h.Validate()
	if err != nil {
		return Reply{}, err
	}
	parent, err := s.root.OpenRoot(filepath.Dir(dest))
	if err != nil {
		return Reply{}, fmt.Errorf("destination directory is not available in the approved receive directory")
	}
	defer parent.Close()
	base := filepath.Base(dest)
	if _, err := parent.Lstat(base); !os.IsNotExist(err) {
		return Reply{}, fmt.Errorf("destination exists or cannot be inspected")
	}
	var suffix [16]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return Reply{}, err
	}
	tmp := stagingPrefix + hex.EncodeToString(suffix[:])
	f, err := s.stage.OpenFile(tmp, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return Reply{}, fmt.Errorf("could not create staging file")
	}
	defer func() {
		_ = f.Close()
		_ = s.stage.Remove(tmp)
	}()
	if err := ready(); err != nil {
		return Reply{}, err
	}
	if _, err := io.CopyN(f, r, h.Size); err != nil {
		return Reply{}, fmt.Errorf("incomplete transfer")
	}
	if _, err := r.ReadByte(); err != io.EOF {
		return Reply{}, fmt.Errorf("unexpected data after the declared file")
	}
	if err := f.Sync(); err != nil {
		return Reply{}, fmt.Errorf("could not sync staging file")
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return Reply{}, fmt.Errorf("could not reread staged file")
	}
	hash := sha256.New()
	n, err := io.Copy(hash, f)
	remoteHash := hex.EncodeToString(hash.Sum(nil))
	if err != nil || n != h.Size || !strings.EqualFold(remoteHash, h.Hash) {
		return Reply{}, fmt.Errorf("staged bytes did not match the expected SHA-256 and size")
	}
	if err := f.Close(); err != nil {
		return Reply{}, fmt.Errorf("could not close staging file")
	}
	// Link publishes the verified file without a check-then-overwrite race.
	if err := s.root.Link(filepath.Join(stagingDir, tmp), dest); err != nil {
		return Reply{}, fmt.Errorf("could not publish without overwrite; destination must support hard links")
	}
	return Reply{Hash: remoteHash, Size: n}, nil
}
