package command

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
)

func (c Catalog) Serve(channel io.ReadWriter) {
	r := bufio.NewReaderSize(channel, 512)
	enc := json.NewEncoder(channel)
	var q Request
	b, err := r.ReadSlice('\n')
	if err != nil || json.Unmarshal(b, &q) != nil {
		_ = enc.Encode(Reply{Error: "malformed command request"})
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		// A request has no body; any more input or a peer close cancels it.
		_, _ = r.ReadByte()
		cancel()
	}()
	result, err := c.Run(ctx, q)
	if err != nil {
		_ = enc.Encode(Reply{Error: err.Error()})
		return
	}
	_ = enc.Encode(Reply{Result: &result})
}
