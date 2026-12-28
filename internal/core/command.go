package core

import (
	"errors"
	"fmt"
	"io"

	"github.com/codecrafters-io/redis-starter-go/internal/data_structure"
)

// KVCmd is a parsed command. Cmd is the uppercase command name and Args
// contains the arguments without the command name.
type KVCmd struct {
	Cmd  string
	Args []string
}

// Evaluator executes commands against a Store owned by the event loop. The
// store is not concurrency-safe: every Eval call must run on the single
// event-loop goroutine. Do not add a timer or cleanup goroutine that mutates
// the store without re-syncing this invariant (mutex or moving expiry handling
// into that goroutine).
type Evaluator struct {
	store *data_structure.Store
}

// NewEvaluator returns an evaluator with an empty store.
func NewEvaluator() *Evaluator {
	return &Evaluator{store: data_structure.NewStore()}
}

// Eval evaluates cmd and returns the encoded reply. It performs no I/O; the
// caller writes the reply. Unknown commands return an error, while command
// errors such as arity failures are returned as encoded replies.
func (e *Evaluator) Eval(cmd *KVCmd) ([]byte, error) {
	if cmd == nil {
		return nil, fmt.Errorf("nil command")
	}
	switch cmd.Cmd {
	case "PING":
		return cmdPING(cmd.Args), nil
	case "ECHO":
		return cmdECHO(cmd.Args), nil
	case "SET":
		return e.cmdSET(cmd.Args), nil
	case "GET":
		return e.cmdGET(cmd.Args), nil
	case "RPUSH":
		return e.cmdRPUSH(cmd.Args), nil
	case "LRANGE":
		return e.cmdLRANGE(cmd.Args), nil
	default:
		return nil, fmt.Errorf("command not found: %s", cmd.Cmd)
	}
}

// EvalAndResponse writes Eval's reply to c. It is a compatibility adapter for
// callers that prefer a write-oriented API; production uses Eval and writes to
// its output buffer at the transport boundary.
func (e *Evaluator) EvalAndResponse(cmd *KVCmd, c io.ReadWriter) error {
	res, err := e.Eval(cmd)
	if err != nil {
		return err
	}
	_, err = c.Write(res)
	return err
}

func (e *Evaluator) cmdSET(args []string) []byte {
	switch len(args) {
	case 2:
		e.store.SetString(args[0], args[1])
	case 4:
		if args[2] != "EX" && args[2] != "PX" {
			return Encode(errors.New("ERR syntax error. Try HELP."), false)
		}
		if err := e.store.SetStringWithExpiry(args[0], args[1], args[2], args[3]); err != nil {
			return Encode(err, false)
		}
	default:
		return Encode(errors.New("ERR wrong number of arguments for 'SET' command"), false)
	}
	return Encode("OK", true)
}

func (e *Evaluator) cmdGET(args []string) []byte {
	if len(args) != 1 {
		return Encode(errors.New("ERR wrong number of arguments for 'GET' command"), false)
	}
	value, ok := e.store.GetString(args[0])
	if !ok {
		return Encode(nil, false)
	}
	return Encode(value, false)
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
