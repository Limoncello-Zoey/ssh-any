// Package transfer implements the bounded file verification subsystem.
package transfer

import (
	"bufio"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
)

const Subsystem = "sshany-upload-v1"
const MaxSize int64 = 2 << 30
const HeaderLimit = 4096
const stagingPrefix = ".sshany-part-"

type Header struct {
	Path string `json:"remote_path"`
	Size int64  `json:"size"`
	Hash string `json:"sha256"`
}

type Reply struct {
	Ready bool   `json:"ready,omitempty"`
	Hash  string `json:"sha256,omitempty"`
	Size  int64  `json:"size,omitempty"`
	Error string `json:"error,omitempty"`
}

func ReadJSON(r *bufio.Reader, v any) error {
	b, err := r.ReadSlice('\n')
	if err != nil || len(b) > HeaderLimit {
		return fmt.Errorf("missing or oversized transfer frame")
	}
	return json.Unmarshal(b, v)
}

func (h Header) Validate() (string, error) {
	b, err := hex.DecodeString(h.Hash)
	if err != nil || len(b) != 32 || h.Size < 0 || h.Size > MaxSize {
		return "", fmt.Errorf("invalid size or SHA-256")
	}
	if h.Path == "." || len(h.Path) > 512 || !fs.ValidPath(h.Path) || strings.ContainsAny(h.Path, "\\:\x00") {
		return "", fmt.Errorf("destination must be a relative slash-separated path inside the receive directory")
	}
	for part := range strings.SplitSeq(h.Path, "/") {
		if strings.EqualFold(part, stagingDir) || strings.HasPrefix(strings.ToLower(part), stagingPrefix) || strings.TrimRight(part, " .") != part {
			return "", fmt.Errorf("destination contains a reserved component")
		}
	}
	return filepath.Localize(h.Path)
}
