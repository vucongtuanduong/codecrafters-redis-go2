package core

import (
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func wantCMD(cmd string, args ...string) *KVCmd {
	if args == nil {
		args = []string{}
	}
	return &KVCmd{Cmd: cmd, Args: args}
}

func TestParseOneComplete(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want *KVCmd
	}{
		{name: "ping", in: "*1\r\n$4\r\nPING\r\n", want: wantCMD("PING")},
		{name: "echo", in: "*2\r\n$4\r\nECHO\r\n$3\r\nhey\r\n", want: wantCMD("ECHO", "hey")},
		{name: "lowercase", in: "*1\r\n$4\r\nping\r\n", want: wantCMD("PING")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd, consumed, err := parseOne([]byte(tt.in))
			if err != nil {
				t.Fatalf("parseOne(%q) error: %v", tt.in, err)
			}
			if consumed != len(tt.in) {
				t.Fatalf("parseOne(%q) consumed = %d, want %d", tt.in, consumed, len(tt.in))
			}
			if cmd.Cmd != tt.want.Cmd || !reflect.DeepEqual(cmd.Args, tt.want.Args) {
				t.Fatalf("parseOne(%q) = %+v, want %+v", tt.in, cmd, tt.want)
			}
		})
	}
}

func TestParseOneIncomplete(t *testing.T) {
	tests := []struct {
		name string
		in   string
	}{
		{name: "empty", in: ""},
		{name: "type", in: "*"},
		{name: "array length", in: "*1"},
		{name: "array length CRLF", in: "*1\r"},
		{name: "bulk length", in: "*1\r\n$"},
		{name: "bulk data", in: "*1\r\n$4\r\nPI"},
		{name: "bulk CRLF", in: "*1\r\n$4\r\nPING\r"},
		{name: "array element incomplete", in: "*2\r\n$1\r\na\r\n$1\r\nb"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd, consumed, err := parseOne([]byte(tt.in))
			if !errors.Is(err, ErrIncomplete) {
				t.Fatalf("parseOne(%q) error = %v, want ErrIncomplete", tt.in, err)
			}
			if cmd != nil {
				t.Fatalf("parseOne(%q) = %+v, want nil", tt.in, cmd)
			}
			if consumed != 0 {
				t.Fatalf("parseOne(%q) consumed = %d, want 0", tt.in, consumed)
			}
		})
	}
}

func TestParseCommandsPipeline(t *testing.T) {
	in := "*1\r\n$4\r\nPING\r\n*2\r\n$4\r\nECHO\r\n$3\r\nhey\r\n*1\r\n$4\r\nPING\r\n"
	cmds, consumed, err := ParseCommands([]byte(in))
	if err != nil {
		t.Fatalf("ParseCommands(%q) error: %v", in, err)
	}
	if consumed != len(in) {
		t.Fatalf("ParseCommands(%q) consumed = %d, want %d", in, consumed, len(in))
	}
	if len(cmds) != 3 {
		t.Fatalf("ParseCommands(%q) returned %d commands, want 3", in, len(cmds))
	}
	if cmds[0].Cmd != "PING" || len(cmds[0].Args) != 0 {
		t.Fatalf("command 0 = %+v, want PING", cmds[0])
	}
	if cmds[1].Cmd != "ECHO" || !reflect.DeepEqual(cmds[1].Args, []string{"hey"}) {
		t.Fatalf("command 1 = %+v, want ECHO hey", cmds[1])
	}
	if cmds[2].Cmd != "PING" || len(cmds[2].Args) != 0 {
		t.Fatalf("command 2 = %+v, want PING", cmds[2])
	}
}

func TestParseCommandsIncompleteTrailer(t *testing.T) {
	first := "*1\r\n$4\r\nPING\r\n"
	in := first + "*1\r\n$4\r\nPI"
	cmds, consumed, err := ParseCommands([]byte(in))
	if !errors.Is(err, ErrIncomplete) {
		t.Fatalf("ParseCommands(%q) error = %v, want ErrIncomplete", in, err)
	}
	if len(cmds) != 1 {
		t.Fatalf("ParseCommands(%q) returned %d commands, want 1", in, len(cmds))
	}
	if consumed != len(first) {
		t.Fatalf("ParseCommands(%q) consumed = %d, want %d", in, consumed, len(first))
	}
	if got := string([]byte(in)[consumed:]); got != "*1\r\n$4\r\nPI" {
		t.Fatalf("leftover = %q, want %q", got, "*1\r\n$4\r\nPI")
	}
}

func TestParseCommandsMalformed(t *testing.T) {
	first := "*1\r\n$4\r\nPING\r\n"
	second := "*1\r\n$4\r\nPING\r\n"
	in := first + second + "*abc\r\n"
	cmds, consumed, err := ParseCommands([]byte(in))
	if err == nil || errors.Is(err, ErrIncomplete) {
		t.Fatalf("ParseCommands(%q) error = %v, want malformed error", in, err)
	}
	if len(cmds) != 2 {
		t.Fatalf("ParseCommands(%q) returned %d commands, want 2", in, len(cmds))
	}
	if consumed != len(first)+len(second) {
		t.Fatalf("ParseCommands(%q) consumed = %d, want %d", in, consumed, len(first)+len(second))
	}
}

func TestParseCommandsLargeAndBinary(t *testing.T) {
	arg := strings.Repeat("a", 1000)
	in := "*2\r\n$4\r\nECHO\r\n$" + strconv.Itoa(len(arg)) + "\r\n" + arg + "\r\n"
	cmds, consumed, err := ParseCommands([]byte(in))
	if err != nil {
		t.Fatalf("ParseCommands(%q) error: %v", in, err)
	}
	if consumed != len(in) {
		t.Fatalf("ParseCommands(%q) consumed = %d, want %d", in, consumed, len(in))
	}
	if len(cmds) != 1 || cmds[0].Cmd != "ECHO" || !reflect.DeepEqual(cmds[0].Args, []string{arg}) {
		t.Fatalf("ParseCommands(%q) = %+v, want ECHO with %d-byte arg", in, cmds, len(arg))
	}

	binary := "\x00\xff"
	in2 := "*2\r\n$4\r\nECHO\r\n$" + strconv.Itoa(len(binary)) + "\r\n" + binary + "\r\n"
	cmds2, consumed2, err2 := ParseCommands([]byte(in2))
	if err2 != nil {
		t.Fatalf("ParseCommands(%q) error: %v", in2, err2)
	}
	if consumed2 != len(in2) {
		t.Fatalf("ParseCommands(%q) consumed = %d, want %d", in2, consumed2, len(in2))
	}
	if len(cmds2) != 1 || cmds2[0].Cmd != "ECHO" || !reflect.DeepEqual(cmds2[0].Args, []string{binary}) {
		t.Fatalf("ParseCommands(%q) = %+v, want ECHO with binary arg", in2, cmds2)
	}
}

func TestParseCommandsArrayTooLong(t *testing.T) {
	_, _, err := ParseCommands([]byte("*4097\r\n"))
	if err == nil {
		t.Fatal("ParseCommands(huge array) = nil error, want a limit error")
	}
	if errors.Is(err, ErrIncomplete) {
		t.Fatalf("ParseCommands(huge array) = %v, want a limit error", err)
	}
}

func TestParseCommandsBulkTooLarge(t *testing.T) {
	_, _, err := ParseCommands([]byte("$16777217\r\n"))
	if err == nil {
		t.Fatal("ParseCommands(huge bulk) = nil error, want a limit error")
	}
	if errors.Is(err, ErrIncomplete) {
		t.Fatalf("ParseCommands(huge bulk) = %v, want a limit error", err)
	}
}

func TestParseCommandsArrayLimitBoundary(t *testing.T) {
	var in strings.Builder
	in.WriteString("*4096\r\n")
	for i := 0; i < 4096; i++ {
		in.WriteString("+x\r\n")
	}
	cmds, consumed, err := ParseCommands([]byte(in.String()))
	if err != nil {
		t.Fatalf("ParseCommands(4096 elements) error: %v", err)
	}
	// The first element is the command, so 4096 array elements yield 4095 args.
	if len(cmds) != 1 || len(cmds[0].Args) != 4095 {
		t.Fatalf("ParseCommands(4096 elements) = %d commands with %d args, want 1 with 4095", len(cmds), len(cmds[0].Args))
	}
	if consumed != len(in.String()) {
		t.Fatalf("consumed = %d, want %d", consumed, len(in.String()))
	}
}

func FuzzParseCommands(f *testing.F) {
	f.Add([]byte("*1\r\n$4\r\nPING\r\n"))
	f.Add([]byte("*2\r\n$3\r\nSET\r\n$1\r\nk\r\n$1\r\nv\r\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		cmds, consumed, err := ParseCommands(data)
		if consumed > len(data) {
			t.Fatalf("consumed %d > len %d", consumed, len(data))
		}
		if err == nil && consumed != len(data) {
			t.Fatalf("successful parse consumed %d of %d", consumed, len(data))
		}
		if err != nil && !errors.Is(err, ErrIncomplete) {
			// Malformed input is allowed; it must not panic or consume too much.
			return
		}
		for _, cmd := range cmds {
			if cmd == nil {
				t.Fatalf("nil command in %q", data)
			}
		}
	})
}
