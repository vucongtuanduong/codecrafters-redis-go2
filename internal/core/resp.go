package core

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/codecrafters-io/redis-starter-go/internal/constant"
)

const (
	// maxBulkLength matches the per-connection inbound buffer cap so a length
	// field cannot make the parser allocate far more than the connection can
	// ever deliver.
	maxBulkLength = 16 << 20
	// maxArrayLength bounds the preallocation in readArray. RESP does not set
	// an array limit, but this server's commands are small; rejecting an
	// oversized array is cheaper than risking a large allocation from a header.
	maxArrayLength = 4096
)

// Encode encodes value as a RESP value. isSimpleString only applies to strings.
func Encode(value interface{}, isSimpleString bool) []byte {
	switch v := value.(type) {
	case string:
		if isSimpleString {
			return []byte("+" + v + constant.RespTerminator)
		}
		return []byte("$" + strconv.Itoa(len(v)) + constant.RespTerminator + v + constant.RespTerminator)
	case int64:
		return []byte(":" + strconv.FormatInt(v, 10) + constant.RespTerminator)
	case int32:
		return Encode(int64(v), false)
	case int16:
		return Encode(int64(v), false)
	case int8:
		return Encode(int64(v), false)
	case int:
		return Encode(int64(v), false)
	case error:
		return []byte("-" + v.Error() + constant.RespTerminator)
	case []string:
		return encodeStringArray(v)
	case [][]string:
		var buf bytes.Buffer
		fmt.Fprintf(&buf, "*%d\r\n", len(v))
		for _, sa := range v {
			buf.Write(encodeStringArray(sa))
		}
		return buf.Bytes()
	case []interface{}:
		var buf bytes.Buffer
		fmt.Fprintf(&buf, "*%d\r\n", len(v))
		for _, item := range v {
			buf.Write(Encode(item, false))
		}
		return buf.Bytes()
	default:
		return constant.RespNil
	}
}

func encodeString(s string) []byte {
	return []byte("$" + strconv.Itoa(len(s)) + constant.RespTerminator + s + constant.RespTerminator)
}

func encodeStringArray(sa []string) []byte {
	var buf bytes.Buffer
	fmt.Fprintf(&buf, "*%d\r\n", len(sa))
	for _, s := range sa {
		buf.Write(encodeString(s))
	}
	return buf.Bytes()
}

// Decode parses one RESP value from data. Trailing bytes are ignored.
func Decode(data []byte) (interface{}, error) {
	v, err := readValue(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return v, nil
}

// ParseCmd parses a RESP request array into a MemKVCmd.
func ParseCmd(data []byte) (*KVCmd, error) {
	v, err := Decode(data)
	if err != nil {
		return nil, err
	}
	return parseCmdValue(v)
}

// ReadCommand reads one RESP request from r and returns it as a command.
func ReadCommand(r *bufio.Reader) (*KVCmd, error) {
	v, err := readValue(r)
	if err != nil {
		return nil, err
	}
	return parseCmdValue(v)
}

type byteReader interface {
	io.Reader
	io.ByteReader
}

func readValue(r byteReader) (interface{}, error) {
	b, err := r.ReadByte()
	if err != nil {
		return nil, err
	}
	switch b {
	case '+':
		return readLine(r)
	case '-':
		return readLine(r)
	case ':':
		return readInt64(r)
	case '$':
		return readBulk(r)
	case '*':
		return readArray(r)
	default:
		return nil, fmt.Errorf("unsupported RESP type %q", b)
	}
}

func readLine(r byteReader) (string, error) {
	var b strings.Builder
	for {
		c, err := r.ReadByte()
		if err != nil {
			return "", err
		}
		if c == '\n' {
			break
		}
		b.WriteByte(c)
	}
	line := b.String()
	if !strings.HasSuffix(line, "\r") {
		return "", fmt.Errorf("missing CRLF")
	}
	return strings.TrimSuffix(line, "\r"), nil
}

func readInt64(r byteReader) (int64, error) {
	line, err := readLine(r)
	if err != nil {
		return 0, err
	}
	n, err := strconv.ParseInt(line, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid integer: %w", err)
	}
	return n, nil
}

func readBulk(r byteReader) (interface{}, error) {
	n, err := readInt64(r)
	if err != nil {
		return nil, err
	}
	if n == -1 {
		return nil, nil
	}
	if n < -1 {
		return nil, fmt.Errorf("invalid bulk length %d", n)
	}
	if n > maxBulkLength {
		return nil, fmt.Errorf("bulk string too large: %d", n)
	}
	buf := make([]byte, n+2)
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, err
	}
	if buf[n] != '\r' || buf[n+1] != '\n' {
		return "", fmt.Errorf("missing CRLF after bulk string")
	}
	return string(buf[:n]), nil
}

func readArray(r byteReader) (interface{}, error) {
	n, err := readInt64(r)
	if err != nil {
		return nil, err
	}
	if n == -1 {
		return nil, nil
	}
	if n < -1 {
		return nil, fmt.Errorf("invalid array length %d", n)
	}
	if n > maxArrayLength {
		return nil, fmt.Errorf("array too long: %d", n)
	}
	arr := make([]interface{}, 0, n)
	for i := 0; i < int(n); i++ {
		v, err := readValue(r)
		if err != nil {
			return nil, fmt.Errorf("reading array element %d: %w", i, err)
		}
		arr = append(arr, v)
	}
	return arr, nil
}

// ParseCmdValue converts a decoded RESP array into a MemKVCmd.
func parseCmdValue(v interface{}) (*KVCmd, error) {
	arr, ok := v.([]interface{})
	if !ok {
		return nil, fmt.Errorf("command must be an array")
	}
	if len(arr) == 0 {
		return nil, fmt.Errorf("empty command")
	}
	tokens := make([]string, len(arr))
	for i, elem := range arr {
		s, ok := elem.(string)
		if !ok {
			return nil, fmt.Errorf("command argument %d is not a string", i)
		}
		tokens[i] = s
	}
	return &KVCmd{Cmd: strings.ToUpper(tokens[0]), Args: tokens[1:]}, nil
}
