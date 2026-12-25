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
		{name: "echo", cmd: &KVCmd{Cmd: "ECHO", Args: []string{"hey"}}, want: "$3\r\nhey\r\n"},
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

func TestCmdECHO(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "echo", args: []string{"hey"}, want: "$3\r\nhey\r\n"},
		{name: "empty argument", args: []string{""}, want: "$0\r\n\r\n"},
		{name: "spaces", args: []string{"hello world"}, want: "$11\r\nhello world\r\n"},
		{name: "unicode", args: []string{"hé"}, want: "$3\r\nhé\r\n"},
		{name: "no args", args: nil, want: "-ERR wrong number of arguments for 'ECHO' command\r\n"},
		{name: "too many args", args: []string{"a", "b"}, want: "-ERR wrong number of arguments for 'ECHO' command\r\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(cmdECHO(tt.args)); got != tt.want {
				t.Fatalf("cmdECHO(%q) = %q, want %q", tt.args, got, tt.want)
			}
		})
	}
}

func TestEvalEchoIntegration(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "uppercase", in: "*2\r\n$4\r\nECHO\r\n$3\r\nhey\r\n", want: "$3\r\nhey\r\n"},
		{name: "lowercase", in: "*2\r\n$4\r\necho\r\n$3\r\nhey\r\n", want: "$3\r\nhey\r\n"},
		{name: "mixed case", in: "*2\r\n$4\r\nEcHo\r\n$3\r\nhey\r\n", want: "$3\r\nhey\r\n"},
		{name: "spaces", in: "*2\r\n$4\r\nECHO\r\n$11\r\nhello world\r\n", want: "$11\r\nhello world\r\n"},
		{name: "empty argument", in: "*2\r\n$4\r\nECHO\r\n$0\r\n\r\n", want: "$0\r\n\r\n"},
		{name: "unicode", in: "*2\r\n$4\r\nECHO\r\n$3\r\nhé\r\n", want: "$3\r\nhé\r\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd, err := ParseCmd([]byte(tt.in))
			if err != nil {
				t.Fatalf("ParseCmd(%q) error: %v", tt.in, err)
			}
			var buf bytes.Buffer
			if err := EvalAndResponse(cmd, &buf); err != nil {
				t.Fatalf("EvalAndResponse error: %v", err)
			}
			if buf.String() != tt.want {
				t.Fatalf("EvalAndResponse(%q) = %q, want %q", tt.in, buf.String(), tt.want)
			}
		})
	}
}
