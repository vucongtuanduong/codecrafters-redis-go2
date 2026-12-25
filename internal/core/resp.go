package core

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/codecrafters-io/redis-starter-go/internal/constant"
)

type RespValue struct {
	Typ   constant.RespType
	Str   string
	Num   int64
	Bulk  []byte
	Array []*RespValue
}

// WriteSimpleString encodes a simple string with the RESP2 '+' prefix.
func WriteSimpleString(s string) []byte {
	return fmt.Appendf(nil, "%c%s%s", constant.RespSimpleString, s, constant.RespTerminator)
}

// WriteError encodes an error with the RESP2 '-' prefix.
func WriteError(msg string) []byte {
	return fmt.Appendf(nil, "%c%s%s", constant.RespError, msg, constant.RespTerminator)
}

// WriteInteger encodes an integer (signed sizes) with the RESP2 ':' prefix.
func WriteInteger(v any) []byte {
	switch v.(type) {
	case int64, int32, int16, int8, int:
		return fmt.Appendf(nil, "%c%d%s", constant.RespInteger, v, constant.RespTerminator)
	default:
		return nil
	}
}

// ReadSimpleString reads a RESP2 simple string from data. The second return
// value is the offset of the next unread byte.
func ReadSimpleString(data []byte) (string, int, error) {
	pos := 1
	for data[pos] != constant.RespR {
		pos++
	}
	return string(data[1:pos]), pos + 2, nil
}

// ReadError reads a RESP2 error; it has the same framing as a simple string.
func ReadError(data []byte) (string, int, error) {
	return ReadSimpleString(data)
}

// ReadInteger reads a RESP2 integer, including an optional sign.
func ReadInteger(data []byte) (int, int, error) {
	startPos := 1
	pos := startPos
	for data[pos] != constant.RespR {
		pos++
	}
	n, err := strconv.Atoi(string(data[startPos:pos]))
	if err != nil {
		return 0, 0, err
	}
	return n, pos + 2, nil
}

// ReadCommand reads a single RESP request from r and returns its arguments.
// Requests are arrays of bulk strings; a single bulk string or simple string
// is also accepted.
func ReadCommand(r *bufio.Reader) ([]string, error) {
	line, err := readCRLFLine(r)
	if err != nil {
		return nil, err
	}
	if len(line) == 0 {
		return nil, fmt.Errorf("empty RESP frame")
	}

	switch line[0] {
	case '*':
		n, err := strconv.Atoi(line[1:])
		if err != nil {
			return nil, fmt.Errorf("invalid array length: %w", err)
		}
		if n < 0 {
			return nil, fmt.Errorf("invalid array length %d", n)
		}
		args := make([]string, 0, n)
		for i := 0; i < n; i++ {
			arg, err := readBulkElement(r)
			if err != nil {
				return nil, fmt.Errorf("reading array element %d: %w", i, err)
			}
			args = append(args, arg)
		}
		return args, nil
	case '$':
		s, err := readBulkPayload(r, line)
		if err != nil {
			return nil, err
		}
		return []string{s}, nil
	case '+', '-':
		return []string{line[1:]}, nil
	default:
		return nil, fmt.Errorf("unsupported RESP type %q", line[0])
	}
}

const maxBulkLength = 64 << 20

// readCRLFLine reads one line including its type prefix, without the CRLF.
func readCRLFLine(r *bufio.Reader) (string, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return "", err
	}
	if !strings.HasSuffix(line, "\r\n") {
		return "", fmt.Errorf("missing CRLF at end of line")
	}
	return strings.TrimSuffix(line, "\r\n"), nil
}

// readBulkElement reads one bulk string element, including its length line.
func readBulkElement(r *bufio.Reader) (string, error) {
	line, err := readCRLFLine(r)
	if err != nil {
		return "", err
	}
	return readBulkPayload(r, line)
}

// readBulkPayload reads the payload of a bulk string whose length line was
// already read (that line must start with '$').
func readBulkPayload(r *bufio.Reader, line string) (string, error) {
	if len(line) == 0 || line[0] != '$' {
		return "", fmt.Errorf("expected bulk string, got %q", line)
	}
	n, err := strconv.Atoi(line[1:])
	if err != nil {
		return "", fmt.Errorf("invalid bulk length: %w", err)
	}
	if n < 0 {
		return "", fmt.Errorf("null bulk string not allowed in command")
	}
	if n > maxBulkLength {
		return "", fmt.Errorf("bulk string too large: %d", n)
	}
	buf := make([]byte, n+2)
	if _, err := io.ReadFull(r, buf); err != nil {
		return "", err
	}
	if buf[n] != '\r' || buf[n+1] != '\n' {
		return "", fmt.Errorf("missing CRLF after bulk string")
	}
	return string(buf[:n]), nil
}
