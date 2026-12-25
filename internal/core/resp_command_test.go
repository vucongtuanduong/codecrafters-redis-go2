package core

import (
	"bufio"
	"slices"
	"strings"
	"testing"
)

func TestReadCommand(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []string
	}{
		{name: "ping", in: "*1\r\n$4\r\nPING\r\n", want: []string{"PING"}},
		{name: "set", in: "*3\r\n$3\r\nSET\r\n$3\r\nfoo\r\n$3\r\nbar\r\n", want: []string{"SET", "foo", "bar"}},
		{name: "bulk with spaces", in: "*2\r\n$11\r\nhello world\r\n$1\r\nx\r\n", want: []string{"hello world", "x"}},
		{name: "empty bulk", in: "*2\r\n$0\r\n\r\n$1\r\nx\r\n", want: []string{"", "x"}},
		{name: "simple string", in: "+OK\r\n", want: []string{"OK"}},
		{name: "single bulk", in: "$5\r\nhello\r\n", want: []string{"hello"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ReadCommand(bufio.NewReader(strings.NewReader(tt.in)))
			if err != nil {
				t.Fatalf("ReadCommand(%q) error: %v", tt.in, err)
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("ReadCommand(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestReadCommandErrors(t *testing.T) {
	tests := []struct {
		name string
		in   string
	}{
		{name: "missing CRLF", in: "*1\r\n$4\r\nPING\nX"},
		{name: "bad array length", in: "*x\r\n"},
		{name: "element is not bulk", in: "*1\r\n+OK\r\n"},
		{name: "unsupported type", in: "?1\r\n"},
		{name: "null bulk", in: "*1\r\n$-1\r\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := ReadCommand(bufio.NewReader(strings.NewReader(tt.in))); err == nil {
				t.Fatalf("ReadCommand(%q) = nil error, want error", tt.in)
			}
		})
	}
}
