package core

import (
	"bytes"
	"errors"
	"io"
)

// ErrIncomplete reports that the buffer ends in the middle of a RESP value.
var ErrIncomplete = errors.New("incomplete RESP payload")

// parseOne parses one complete command from buf. It returns the number of bytes
// consumed by that command. If buf ends in the middle of a value, it returns
// ErrIncomplete and zero consumed. If the value is complete but not a command,
// it returns a malformed error and the consumed offset.
func parseOne(buf []byte) (*KVCmd, int, error) {
	r := bytes.NewReader(buf)
	v, err := readValue(r)
	if err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, 0, ErrIncomplete
		}
		return nil, 0, err
	}
	consumed := len(buf) - r.Len()
	cmd, err := parseCmdValue(v)
	if err != nil {
		return nil, consumed, err
	}
	return cmd, consumed, nil
}

// ParseCommands parses all complete commands in buf. If a trailing value is
// incomplete, it returns the complete commands, the number of bytes consumed by
// them, and ErrIncomplete. If a malformed value is found, it returns the
// commands parsed before it, the offset of the malformed value, and that error.
func ParseCommands(buf []byte) ([]*KVCmd, int, error) {
	cmds := make([]*KVCmd, 0)
	consumed := 0
	for consumed < len(buf) {
		cmd, n, err := parseOne(buf[consumed:])
		if err == ErrIncomplete {
			return cmds, consumed, err
		}
		if err != nil {
			return cmds, consumed, err
		}
		cmds = append(cmds, cmd)
		consumed += n
	}
	return cmds, consumed, nil
}
