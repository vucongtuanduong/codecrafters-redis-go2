package main

import (
	"bytes"
	"testing"

	"github.com/codecrafters-io/redis-starter-go/internal/core"
)

func TestResponseRwPING(t *testing.T) {
	var buf bytes.Buffer
	responseRw(core.NewEvaluator(), &core.KVCmd{Cmd: "PING"}, &buf)
	if got, want := buf.String(), "+PONG\r\n"; got != want {
		t.Fatalf("responseRw(PING) = %q, want %q", got, want)
	}
}

func TestResponseRwUnknown(t *testing.T) {
	var buf bytes.Buffer
	responseRw(core.NewEvaluator(), &core.KVCmd{Cmd: "FOO"}, &buf)
	if got, want := buf.String(), "-command not found: FOO\r\n"; got != want {
		t.Fatalf("responseRw(FOO) = %q, want %q", got, want)
	}
}

func TestResponseRwSETGET(t *testing.T) {
	eval := core.NewEvaluator()
	var buf bytes.Buffer
	responseRw(eval, &core.KVCmd{Cmd: "SET", Args: []string{"f", "bar"}}, &buf)
	buf.Reset()
	responseRw(eval, &core.KVCmd{Cmd: "GET", Args: []string{"f"}}, &buf)
	if got, want := buf.String(), "$3\r\nbar\r\n"; got != want {
		t.Fatalf("responseRw GET after SET = %q, want %q", got, want)
	}
}
