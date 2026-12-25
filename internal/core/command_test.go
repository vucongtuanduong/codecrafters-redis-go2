package core

import (
	"bytes"
	"testing"
)

func TestCmdPING(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "no args", args: nil, want: "+PONG\r\n"},
		{name: "message", args: []string{"hi"}, want: "$2\r\nhi\r\n"},
		{name: "too many args", args: []string{"a", "b"}, want: "-ERR wrong number of arguments for 'PING' command\r\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(cmdPING(tt.args)); got != tt.want {
				t.Fatalf("cmdPING(%q) = %q, want %q", tt.args, got, tt.want)
			}
		})
	}
}

func TestEvalAndResponse(t *testing.T) {
	tests := []struct {
		name string
		cmd  *KVCmd
		want string
	}{
		{name: "ping", cmd: &KVCmd{Cmd: "PING"}, want: "+PONG\r\n"},
		{name: "ping message", cmd: &KVCmd{Cmd: "PING", Args: []string{"hi"}}, want: "$2\r\nhi\r\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := EvalAndResponse(tt.cmd, &buf); err != nil {
				t.Fatalf("EvalAndResponse error: %v", err)
			}
			if buf.String() != tt.want {
				t.Fatalf("EvalAndResponse() = %q, want %q", buf.String(), tt.want)
			}
		})
	}
}

func TestEvalAndResponseUnknown(t *testing.T) {
	var buf bytes.Buffer
	if err := EvalAndResponse(&KVCmd{Cmd: "FOO"}, &buf); err == nil {
		t.Fatal("EvalAndResponse unknown = nil error, want error")
	}
	if buf.Len() != 0 {
		t.Fatalf("wrote %q for unknown command, want nothing", buf.String())
	}
}
