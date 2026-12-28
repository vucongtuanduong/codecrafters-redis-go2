package core

import "errors"

// cmdRPUSH implements RPUSH: append one or more elements to a list, creating
// it if missing, and return the new length as a RESP integer.
func (e *Evaluator) cmdRPUSH(args []string) []byte {
	if len(args) < 2 {
		return Encode(errors.New("ERR wrong number of arguments for 'RPUSH' command"), false)
	}
	n, ok := e.store.RPush(args[0], args[1:]...)
	if !ok {
		return Encode(errors.New("ERR WRONGTYPE Operation against a key holding the wrong kind of value"), false)
	}
	return Encode(int64(n), false)
}
func (e *Evaluator) cmdLRANGE(args []string) []byte {
	if len(args) != 3 {
		return Encode(errors.New("ERR wrong number of arguments for 'LRANGE' command"), false)
	}
	res, err := e.store.LRANGE(args[0], args[1], args[2])
	if err != nil {
		return Encode(err, false)
	}
	return Encode(res, false)

}
