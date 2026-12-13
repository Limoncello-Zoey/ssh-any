package main

import (
	"bufio"
	"bytes"
	"slices"
	"strings"
	"testing"

	"sshany/internal/link"
)

func TestPromptSetupSelectsOnlyVisibleLAN(t *testing.T) {
	s := status{Hostname: "fixture", Interfaces: []link.Interface{{Name: "overlay"}, {Name: "wired", Link: "down", Broadcast: true}, {Name: "wifi", Link: "up", Broadcast: true}}}
	var out bytes.Buffer
	r := bufio.NewReader(strings.NewReader("2,1\r\nmy inbox\r\ncommands.json\r\n"))
	names, dir, catalog, err := promptSetup(r, &out, s)
	if err != nil || !slices.Equal(names, []string{"wifi", "wired"}) || dir != "my inbox" || catalog != "commands.json" || strings.Contains(out.String(), "overlay") {
		t.Fatalf("names %v directory %q catalog %q error %v", names, dir, catalog, err)
	}
	for _, input := range []string{"\n", "3\n", "2,2\n", "1\n"} {
		names, _, _, _ := promptSetup(bufio.NewReader(strings.NewReader(input)), &out, s)
		if len(names) != 0 {
			t.Fatalf("unexpected permission for %q", input)
		}
	}
}
