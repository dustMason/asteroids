package server

import (
	"strings"
	"testing"
)

func TestFullServerMessageListsConnectedPlayers(t *testing.T) {
	msg := fullServerMessage([]string{"alice", "bob", "chloe", "drew"})

	for _, want := range []string{
		"Shroids is full right now.",
		"already 4 pilots flying",
		"  alice",
		"  bob",
		"  chloe",
		"  drew",
		"Try again when someone disconnects.",
	} {
		if !strings.Contains(msg, want) {
			t.Fatalf("full server message missing %q:\n%s", want, msg)
		}
	}
}
