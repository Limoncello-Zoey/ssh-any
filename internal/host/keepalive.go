package host

import (
	"context"
	"io"
	"time"
)

const KeepaliveRequest = "keepalive@openssh.com"

type requestSender interface {
	SendRequest(name string, wantReply bool, payload []byte) (bool, []byte, error)
}

func keepalive(ctx context.Context, conn requestSender, raw io.Closer, interval, timeout time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			deadline := time.AfterFunc(timeout, func() { _ = raw.Close() })
			// The SSH response itself proves liveness, including a negative reply.
			_, _, err := conn.SendRequest(KeepaliveRequest, true, nil)
			if !deadline.Stop() || err != nil {
				_ = raw.Close()
				return
			}
		}
	}
}
