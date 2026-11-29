package ptz

import (
	"strings"
	"testing"
)

func TestHandleStopAck(t *testing.T) {
	ResolveURL = func(string) string { return "" }
	got := Handle("sess1", []byte(`{"type":"ptz:stop"}`))
	if got == nil || !strings.Contains(string(got), `"stop"`) {
		t.Fatalf("stop ack: %s", got)
	}
}
