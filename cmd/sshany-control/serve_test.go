package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestWorkerRejectsOutOfOrderCalls(t *testing.T) {
	var out bytes.Buffer
	requests := "not json\n" +
		`{"id":"connect","method":"connect_and_probe","params":{"operator_key":"nonexistent"}}` + "\n" +
		`{"id":"ack","method":"send_connection_ack","params":{"session_id":"no session"}}` + "\n"
	if err := serve(strings.NewReader(requests), &out); err != nil {
		t.Fatal(err)
	}
	d := json.NewDecoder(&out)
	for _, id := range []string{"", "connect", "ack"} {
		var r response
		if err := d.Decode(&r); err != nil || r.ID != id || r.Error == "" || r.Result != nil {
			t.Fatalf("expected rejection for %q: %+v %v", id, r, err)
		}
	}
}
