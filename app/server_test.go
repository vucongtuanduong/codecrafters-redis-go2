package main

import (
	"bytes"
	"testing"

	"github.com/codecrafters-io/redis-starter-go/internal/core"
)

func TestResponseRwPING(t *testing.T) {
	var buf bytes.Buffer
	responseRw(&core.KVCmd{Cmd: "PING"}, &buf)
	if got, want := buf.String(), "+PONG\r\n"; got != want {
		t.Fatalf("responseRw(PING) = %q, want %q", got, want)
	}
}

func TestResponseRwUnknown(t *testing.T) {
	var buf bytes.Buffer
	responseRw(&core.KVCmd{Cmd: "FOO"}, &buf)
	if got, want := buf.String(), "-command not found: FOO\r\n"; got != want {
		t.Fatalf("responseRw(FOO) = %q, want %q", got, want)
	}
}
