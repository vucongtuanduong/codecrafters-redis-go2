package core

import (
	"errors"
	"reflect"
	"testing"
)

func TestEncode(t *testing.T) {
	tests := []struct {
		name   string
		v      interface{}
		simple bool
		want   string
	}{
		{name: "simple string", v: "OK", simple: true, want: "+OK\r\n"},
		{name: "bulk string", v: "hello", want: "$5\r\nhello\r\n"},
		{name: "empty bulk string", v: "", want: "$0\r\n\r\n"},
		{name: "integer", v: int64(-42), want: ":-42\r\n"},
		{name: "error", v: errors.New("ERR bad"), want: "-ERR bad\r\n"},
		{name: "string array", v: []string{"hello", "world"}, want: "*2\r\n$5\r\nhello\r\n$5\r\nworld\r\n"},
		{name: "interface array", v: []interface{}{int64(1), "hello"}, want: "*2\r\n:1\r\n$5\r\nhello\r\n"},
		{name: "string 2d array", v: [][]string{{"hello", "world"}, {"1", "2"}}, want: "*2\r\n*2\r\n$5\r\nhello\r\n$5\r\nworld\r\n*2\r\n$1\r\n1\r\n$1\r\n2\r\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(Encode(tt.v, tt.simple)); got != tt.want {
				t.Fatalf("Encode(%#v, %t) = %q, want %q", tt.v, tt.simple, got, tt.want)
			}
		})
	}
}

func TestDecode(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want interface{}
	}{
		{name: "simple string", in: "+OK\r\n", want: "OK"},
		{name: "error", in: "-ERR bad\r\n", want: "ERR bad"},
		{name: "integer", in: ":-42\r\n", want: int64(-42)},
		{name: "bulk string", in: "$5\r\nhello\r\n", want: "hello"},
		{name: "null bulk", in: "$-1\r\n", want: nil},
		{name: "array", in: "*2\r\n:1\r\n$2\r\nhi\r\n", want: []interface{}{int64(1), "hi"}},
		{name: "nested array", in: "*2\r\n*3\r\n:1\r\n:2\r\n:3\r\n*2\r\n+Hello\r\n-World\r\n", want: []interface{}{[]interface{}{int64(1), int64(2), int64(3)}, []interface{}{"Hello", "World"}}},
		{name: "null array", in: "*-1\r\n", want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Decode([]byte(tt.in))
			if err != nil {
				t.Fatalf("Decode(%q) error: %v", tt.in, err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Decode(%q) = %#v, want %#v", tt.in, got, tt.want)
			}
		})
	}
}

func TestEncodeDecodeRoundTrip(t *testing.T) {
	values := []interface{}{
		"OK",
		"",
		"a\x00b",
		int64(-42),
		nil,
		[]interface{}{"x", int64(7), nil},
		[]interface{}{[]interface{}{"nested"}, []interface{}{"a", "b"}},
	}
	for _, v := range values {
		encoded := Encode(v, false)
		decoded, err := Decode(encoded)
		if err != nil {
			t.Fatalf("Decode(Encode(%#v)) error: %v", v, err)
		}
		if !reflect.DeepEqual(decoded, v) {
			t.Fatalf("round trip %#v = %#v, want %#v", v, decoded, v)
		}
	}
}

func TestDecodeErrors(t *testing.T) {
	tests := []struct {
		name string
		in   string
	}{
		{name: "empty", in: ""},
		{name: "missing CRLF", in: "+OK\n"},
		{name: "invalid integer", in: ":x\r\n"},
		{name: "truncated bulk", in: "$5\r\nhello"},
		{name: "unsupported type", in: "?1\r\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Decode([]byte(tt.in)); err == nil {
				t.Fatalf("Decode(%q) = nil error, want error", tt.in)
			}
		})
	}
}
