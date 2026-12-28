package core

import "testing"

func TestCmdRPUSH(t *testing.T) {
	t.Run("creates new list and returns 1", func(t *testing.T) {
		eval := NewEvaluator()
		res, _ := eval.Eval(&KVCmd{Cmd: "RPUSH", Args: []string{"list_key", "element"}})
		if got := string(res); got != ":1\r\n" {
			t.Fatalf("RPUSH = %q, want %q", got, ":1\r\n")
		}
	})
	t.Run("appends to existing list and returns 2", func(t *testing.T) {
		eval := NewEvaluator()
		eval.Eval(&KVCmd{Cmd: "RPUSH", Args: []string{"list_key", "element"}})
		res, _ := eval.Eval(&KVCmd{Cmd: "RPUSH", Args: []string{"list_key", "bar"}})
		if got := string(res); got != ":2\r\n" {
			t.Fatalf("RPUSH = %q, want %q", got, ":2\r\n")
		}
	})
	t.Run("wrong number of arguments", func(t *testing.T) {
		eval := NewEvaluator()
		res, _ := eval.Eval(&KVCmd{Cmd: "RPUSH", Args: []string{"list_key"}})
		want := "-ERR wrong number of arguments for 'RPUSH' command\r\n"
		if got := string(res); got != want {
			t.Fatalf("RPUSH = %q, want %q", got, want)
		}
	})
	t.Run("wrong type", func(t *testing.T) {
		eval := NewEvaluator()
		eval.Eval(&KVCmd{Cmd: "SET", Args: []string{"str_key", "v"}})
		res, _ := eval.Eval(&KVCmd{Cmd: "RPUSH", Args: []string{"str_key", "x"}})
		want := "-ERR WRONGTYPE Operation against a key holding the wrong kind of value\r\n"
		if got := string(res); got != want {
			t.Fatalf("RPUSH = %q, want %q", got, want)
		}
	})
}
