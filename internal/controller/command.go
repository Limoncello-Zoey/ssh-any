package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"io"

	"golang.org/x/crypto/ssh"
	"sshany/internal/command"
)

func (s *Session) Run(ctx context.Context, q command.Request) (command.Result, error) {
	var result command.Result
	if err := q.Validate(); err != nil {
		return result, err
	}
	stop := context.AfterFunc(ctx, func() { _ = s.raw.Close() })
	defer stop()
	ch, reqs, err := s.client.OpenChannel("session", nil)
	if err != nil {
		return result, err
	}
	defer ch.Close()
	go ssh.DiscardRequests(reqs)
	ok, err := ch.SendRequest("subsystem", true, ssh.Marshal(struct{ Name string }{command.Subsystem}))
	if err != nil {
		return result, err
	}
	if !ok {
		return result, fmt.Errorf("host did not authorize commands on this session")
	}
	if err := json.NewEncoder(ch).Encode(q); err != nil {
		return result, err
	}
	var reply command.Reply
	if err := json.NewDecoder(io.LimitReader(ch, int64(q.Limit)*6+8192)).Decode(&reply); err != nil {
		return result, err
	}
	if reply.Error != "" {
		return result, fmt.Errorf("target command: %s", reply.Error)
	}
	if reply.Result == nil {
		return result, fmt.Errorf("missing command result")
	}
	return *reply.Result, nil
}
