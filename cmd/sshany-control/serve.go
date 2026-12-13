package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"sshany/internal/command"
	"sshany/internal/controller"
	"sshany/internal/discovery"
)

type request struct {
	ID     string          `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

type response struct {
	ID     string `json:"id"`
	Result any    `json:"result,omitempty"`
	Error  string `json:"error,omitempty"`
}

type worker struct {
	pairing controller.Pairing
	session *controller.Session
}

func serve(in io.Reader, out io.Writer) error {
	w := &worker{}
	defer func() {
		if w.session != nil {
			_ = w.session.Close()
		}
	}()
	reader := bufio.NewScanner(in)
	reader.Buffer(make([]byte, 8192), 512<<10)
	enc := json.NewEncoder(out)
	for reader.Scan() {
		var q request
		var r response
		if err := json.Unmarshal(reader.Bytes(), &q); err != nil || q.ID == "" {
			r = response{ID: q.ID, Error: "expected a JSON request with a nonempty id"}
		} else {
			result, err := w.dispatch(q)
			r = response{ID: q.ID, Result: result}
			if err != nil {
				r.Result, r.Error = nil, err.Error()
			}
		}
		if err := enc.Encode(r); err != nil {
			return err
		}
	}
	return reader.Err()
}

func (w *worker) dispatch(q request) (any, error) {
	switch q.Method {
	case "discover_ssh_hosts":
		var p struct {
			Interface string `json:"interface"`
			Wait      int    `json:"wait_seconds"`
			Port      uint16 `json:"discovery_port"`
		}
		if len(q.Params) > 0 {
			if err := json.Unmarshal(q.Params, &p); err != nil {
				return nil, err
			}
		}
		if p.Wait == 0 {
			p.Wait = 3
		}
		if p.Wait < 1 || p.Wait > 60 {
			return nil, fmt.Errorf("wait_seconds must be from 1 to 60")
		}
		if p.Port == 0 {
			p.Port = discovery.Port
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(p.Wait)*time.Second)
		defer cancel()
		candidates, err := discovery.Discover(ctx, p.Port, p.Interface)
		return struct {
			Candidates []discovery.Candidate `json:"candidates"`
		}{candidates}, err

	case "confirm_device_pairing":
		if w.session != nil {
			return nil, fmt.Errorf("close this local worker before pairing a different session")
		}
		w.pairing = controller.Pairing{} // A failed attempt never reuses a previous confirmation.
		var p controller.Selection
		if err := json.Unmarshal(q.Params, &p); err != nil {
			return nil, err
		}
		pairing, err := controller.Pair(p)
		if err == nil {
			w.pairing = pairing
		}
		return pairing, err

	case "connect_and_probe":
		if w.session != nil {
			return nil, fmt.Errorf("this worker already owns an SSH session")
		}
		var p struct {
			Key         string `json:"operator_key"`
			ExistingKey string `json:"existing_ssh_key"`
		}
		if err := json.Unmarshal(q.Params, &p); err != nil {
			return nil, err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		session, info, err := controller.Open(ctx, w.pairing, p.Key, p.ExistingKey)
		if err == nil {
			w.session = session
		}
		return info, err

	case "send_connection_ack":
		var p struct {
			SessionID string `json:"session_id"`
		}
		if err := json.Unmarshal(q.Params, &p); err != nil {
			return nil, err
		}
		if w.session == nil || p.SessionID != w.session.ID() {
			return nil, fmt.Errorf("no matching authenticated session in this worker")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := w.session.Ack(ctx); err != nil {
			return nil, err
		}
		return map[string]any{"ack_sent": true, "session_id": p.SessionID, "nonce": w.pairing.Nonce}, nil
	case "run_remote_command":
		var p struct {
			SessionID string `json:"session_id"`
			command.Request
		}
		if err := json.Unmarshal(q.Params, &p); err != nil {
			return nil, err
		}
		if w.session == nil || p.SessionID != w.session.ID() {
			return nil, fmt.Errorf("no matching authenticated session in this worker")
		}
		if err := p.Request.Validate(); err != nil {
			return nil, err
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(p.Timeout+5)*time.Second)
		defer cancel()
		return w.session.Run(ctx, p.Request)
	case "upload_file_and_verify":
		var p struct {
			SessionID string `json:"session_id"`
			Local     string `json:"local_path"`
			Remote    string `json:"remote_path"`
			Timeout   int    `json:"timeout_seconds"`
		}
		if err := json.Unmarshal(q.Params, &p); err != nil {
			return nil, err
		}
		if w.session == nil || p.SessionID != w.session.ID() {
			return nil, fmt.Errorf("no matching authenticated session in this worker")
		}
		if p.Timeout == 0 {
			p.Timeout = 120
		}
		if p.Timeout < 1 || p.Timeout > 600 {
			return nil, fmt.Errorf("timeout_seconds must be from 1 to 600")
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(p.Timeout)*time.Second)
		defer cancel()
		return w.session.Upload(ctx, p.Local, p.Remote)
	default:
		return nil, fmt.Errorf("unsupported tool %q", q.Method)
	}
}
