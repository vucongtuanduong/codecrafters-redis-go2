package core

import (
	"errors"
	"fmt"
	"io"
)

// KVCmd is a parsed command. Cmd is the uppercase command name and Args
// contains the arguments without the command name.
type KVCmd struct {
	Cmd  string
	Args []string
}

// EvalAndResponse evaluates cmd and writes the encoded reply to c.
func EvalAndResponse(cmd *KVCmd, c io.ReadWriter) error {
	if cmd == nil {
		return fmt.Errorf("nil command")
	}
	var res []byte
	switch cmd.Cmd {
	case "PING":
		res = cmdPING(cmd.Args)
	case "ECHO":
		res = cmdECHO(cmd.Args)
	default:
		return fmt.Errorf("command not found: %s", cmd.Cmd)
	}
	_, err := c.Write(res)
	return err
}

func cmdPING(args []string) []byte {
	if len(args) > 1 {
		return Encode(errors.New("ERR wrong number of arguments for 'PING' command"), false)
	}
	if len(args) == 0 {
		return Encode("PONG", true)
	}
	return Encode(args[0], false)
}
func cmdECHO(args []string) []byte {
	if len(args) != 1 {
		return Encode(errors.New("ERR wrong number of arguments for 'ECHO' command"), false)
	}
	return Encode(args[0], false)
}
