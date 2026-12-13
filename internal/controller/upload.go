package controller

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"golang.org/x/crypto/ssh"

	"sshany/internal/transfer"
)

type UploadResult struct {
	Uploaded         bool   `json:"uploaded"`
	RemotePath       string `json:"remote_path"`
	BytesTransferred int64  `json:"bytes_transferred"`
	LocalSHA256      string `json:"local_sha256"`
	RemoteSHA256     string `json:"remote_sha256"`
	HashMatched      bool   `json:"hash_matched"`
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r contextReader) Read(b []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(b)
}

func (s *Session) Upload(ctx context.Context, local, remote string) (UploadResult, error) {
	var result UploadResult
	info, err := os.Stat(local)
	if err != nil {
		return result, fmt.Errorf("stat local file: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() > transfer.MaxSize {
		return result, fmt.Errorf("local input must be a regular file no larger than %d bytes", transfer.MaxSize)
	}
	f, err := os.Open(local)
	if err != nil {
		return result, err
	}
	defer f.Close()
	hash := sha256.New()
	n, err := io.Copy(hash, io.LimitReader(contextReader{ctx, f}, transfer.MaxSize+1))
	if err != nil || n != info.Size() {
		return result, fmt.Errorf("could not hash unchanged local input")
	}
	h := transfer.Header{Path: remote, Size: n, Hash: hex.EncodeToString(hash.Sum(nil))}
	if _, err := h.Validate(); err != nil {
		return result, err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return result, err
	}
	stop := context.AfterFunc(ctx, func() { _ = s.raw.Close() })
	defer stop()
	ch, requests, err := s.client.OpenChannel("session", nil)
	if err != nil {
		return result, err
	}
	defer ch.Close()
	go ssh.DiscardRequests(requests)
	ok, err := ch.SendRequest("subsystem", true, ssh.Marshal(struct{ Name string }{transfer.Subsystem}))
	if err != nil {
		return result, err
	}
	if !ok {
		return result, fmt.Errorf("host did not authorize upload on this session")
	}
	if err := json.NewEncoder(ch).Encode(h); err != nil {
		return result, err
	}
	r := bufio.NewReaderSize(ch, transfer.HeaderLimit)
	var reply transfer.Reply
	if err := transfer.ReadJSON(r, &reply); err != nil {
		return result, err
	}
	if !reply.Ready || reply.Error != "" {
		return result, fmt.Errorf("target not ready for upload: %s", reply.Error)
	}
	if _, err := io.CopyN(ch, contextReader{ctx, f}, h.Size); err != nil {
		return result, err
	}
	if err := ch.CloseWrite(); err != nil {
		return result, err
	}
	reply = transfer.Reply{}
	if err := transfer.ReadJSON(r, &reply); err != nil {
		return result, err
	}
	if reply.Error != "" {
		return result, fmt.Errorf("target did not publish file: %s", reply.Error)
	}
	if reply.Hash != h.Hash || reply.Size != h.Size {
		return result, fmt.Errorf("target verification receipt does not match the local file")
	}
	return UploadResult{Uploaded: true, RemotePath: remote, BytesTransferred: n, LocalSHA256: h.Hash, RemoteSHA256: reply.Hash, HashMatched: true}, nil
}
