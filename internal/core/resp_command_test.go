package core

import (
	"bufio"
	"reflect"
	"strings"
	"testing"
)

func TestParseCmd(t *testing.T) {
	tests := []struct {
		name string
		in   string
		cmd  KVCmd
	}{
		{
			name: "put",
			in:   "*3\r\n$3\r\nput\r\n$5\r\nhello\r\n$5\r\nworld\r\n",
			cmd:  KVCmd{Cmd: "PUT", Args: []string{"hello", "world"}},
		},
		{
			name: "ping",
			in:   "*1\r\n$4\r\nPING\r\n",
			cmd:  KVCmd{Cmd: "PING", Args: []string{}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd, err := ParseCmd([]byte(tt.in))
			if err != nil {
				t.Fatalf("ParseCmd(%q) error: %v", tt.in, err)
			}
			if cmd.Cmd != tt.cmd.Cmd || !reflect.DeepEqual(cmd.Args, tt.cmd.Args) {
				t.Fatalf("ParseCmd(%q) = %+v, want %+v", tt.in, cmd, tt.cmd)
			}
		})
	}
}

func TestParseCmdErrors(t *testing.T) {
	tests := []struct {
		name string
		in   string
	}{
		{name: "not array", in: "+OK\r\n"},
		{name: "empty array", in: "*0\r\n"},
		{name: "non string arg", in: "*2\r\n:1\r\n$2\r\nhi\r\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := ParseCmd([]byte(tt.in)); err == nil {
				t.Fatalf("ParseCmd(%q) = nil error, want error", tt.in)
			}
		})
	}
}

func TestReadCommand(t *testing.T) {
	r := bufio.NewReader(strings.NewReader("*1\r\n$4\r\nPING\r\n*1\r\n$4\r\nPING\r\n"))
	cmd1, err := ReadCommand(r)
	if err != nil {
		t.Fatalf("ReadCommand 1 error: %v", err)
	}
	if cmd1.Cmd != "PING" || len(cmd1.Args) != 0 {
		t.Fatalf("ReadCommand 1 = %+v, want PING", cmd1)
	}
	cmd2, err := ReadCommand(r)
	if err != nil {
		t.Fatalf("ReadCommand 2 error: %v", err)
	}
	if cmd2.Cmd != "PING" || len(cmd2.Args) != 0 {
		t.Fatalf("ReadCommand 2 = %+v, want PING", cmd2)
	}
}
