package core

import (
	"strconv"
	"testing"
)

const (
	testMaxInt64 = int64(1<<63 - 1)
	testMinInt64 = -1 << 63
)

func TestWriteSimpleString(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "empty", in: "", want: "+\r\n"},
		{name: "ok", in: "OK", want: "+OK\r\n"},
		{name: "with space", in: "hello world", want: "+hello world\r\n"},
		{name: "utf8", in: "héllo", want: "+héllo\r\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(WriteSimpleString(tt.in)); got != tt.want {
				t.Fatalf("WriteSimpleString(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestWriteInteger(t *testing.T) {
	maxInt := int(^uint(0) >> 1)
	minInt := -maxInt - 1
	tests := []struct {
		name string
		in   int
		want string
	}{
		{name: "zero", in: 0, want: ":0\r\n"},
		{name: "positive", in: 42, want: ":42\r\n"},
		{name: "negative", in: -7, want: ":-7\r\n"},
		{name: "max int", in: maxInt, want: ":" + strconv.Itoa(maxInt) + "\r\n"},
		{name: "min int", in: minInt, want: ":" + strconv.Itoa(minInt) + "\r\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(WriteInteger(tt.in)); got != tt.want {
				t.Fatalf("WriteInteger(%d) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestReadSimpleString(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "simple", in: "+OK\r\n", want: "OK"},
		{name: "empty", in: "+\r\n", want: ""},
		{name: "with space", in: "+hello world\r\n", want: "hello world"},
		{name: "utf8", in: "+héllo\r\n", want: "héllo"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, next, err := ReadSimpleString([]byte(tt.in))
			if err != nil {
				t.Fatalf("ReadSimpleString(%q) error: %v", tt.in, err)
			}
			if got != tt.want {
				t.Fatalf("ReadSimpleString(%q) = %q, want %q", tt.in, got, tt.want)
			}
			if next != len(tt.in) {
				t.Fatalf("ReadSimpleString(%q) next = %d, want %d", tt.in, next, len(tt.in))
			}
		})
	}
}

func TestReadSimpleStringNextOffset(t *testing.T) {
	in := []byte("+OK\r\nEXTRA")
	got, next, err := ReadSimpleString(in)
	if err != nil {
		t.Fatalf("ReadSimpleString() error: %v", err)
	}
	if got != "OK" {
		t.Fatalf("got = %q, want %q", got, "OK")
	}
	if next != 5 {
		t.Fatalf("next = %d, want %d", next, 5)
	}
}

func TestReadError(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "generic error",
			in:   "-ERR unknown command\r\n",
			want: "ERR unknown command",
		},
		{
			name: "wrong type error",
			in:   "-WRONGTYPE Operation against a key holding the wrong kind of value\r\n",
			want: "WRONGTYPE Operation against a key holding the wrong kind of value",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, next, err := ReadError([]byte(tt.in))
			if err != nil {
				t.Fatalf("ReadError(%q) error: %v", tt.in, err)
			}
			if got != tt.want {
				t.Fatalf("ReadError(%q) = %q, want %q", tt.in, got, tt.want)
			}
			if next != len(tt.in) {
				t.Fatalf("ReadError(%q) next = %d, want %d", tt.in, next, len(tt.in))
			}
		})
	}
}

func TestReadInteger(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want int64
	}{
		{name: "zero", in: ":0\r\n", want: 0},
		{name: "positive", in: ":42\r\n", want: 42},
		{name: "negative", in: ":-7\r\n", want: -7},
		{name: "plus sign", in: ":+7\r\n", want: 7},
		{name: "max int64", in: ":+9223372036854775807\r\n", want: testMaxInt64},
		{name: "min int64", in: ":-9223372036854775808\r\n", want: testMinInt64},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, next, err := ReadInteger([]byte(tt.in))
			if err != nil {
				t.Fatalf("ReadInteger(%q) error: %v", tt.in, err)
			}
			if int64(got) != tt.want {
				t.Fatalf("ReadInteger(%q) = %d, want %d", tt.in, got, tt.want)
			}
			if next != len(tt.in) {
				t.Fatalf("ReadInteger(%q) next = %d, want %d", tt.in, next, len(tt.in))
			}
		})
	}
}

func TestReadIntegerNextOffset(t *testing.T) {
	in := []byte(":42\r\nEXTRA")
	got, next, err := ReadInteger(in)
	if err != nil {
		t.Fatalf("ReadInteger() error: %v", err)
	}
	if got != 42 {
		t.Fatalf("got = %d, want 42", got)
	}
	if next != 5 {
		t.Fatalf("next = %d, want %d", next, 5)
	}
}

func TestReadIntegerInvalid(t *testing.T) {
	tests := []struct {
		name string
		in   string
	}{
		{name: "not a number", in: ":abc\r\n"},
		{name: "overflow", in: ":99999999999999999999\r\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, _, err := ReadInteger([]byte(tt.in)); err == nil {
				t.Fatalf("ReadInteger(%q) = nil error, want error", tt.in)
			}
		})
	}
}

func TestIntegerRoundTrip(t *testing.T) {
	values := []int64{0, 1, -1, 42, -42, testMaxInt64, testMinInt64}
	for _, v := range values {
		encoded := WriteInteger(int(v))
		got, next, err := ReadInteger(encoded)
		if err != nil {
			t.Fatalf("roundtrip %d: ReadInteger error: %v", v, err)
		}
		if int64(got) != v {
			t.Fatalf("roundtrip %d: got %d", v, got)
		}
		if next != len(encoded) {
			t.Fatalf("roundtrip %d: next = %d, want %d", v, next, len(encoded))
		}
	}
}

func TestSimpleStringRoundTrip(t *testing.T) {
	for _, s := range []string{"", "OK", "hello world", "héllo"} {
		encoded := WriteSimpleString(s)
		got, next, err := ReadSimpleString(encoded)
		if err != nil {
			t.Fatalf("roundtrip %q: ReadSimpleString error: %v", s, err)
		}
		if got != s {
			t.Fatalf("roundtrip %q: got %q", s, got)
		}
		if next != len(encoded) {
			t.Fatalf("roundtrip %q: next = %d, want %d", s, next, len(encoded))
		}
	}
}
