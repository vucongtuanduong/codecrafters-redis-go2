package main

import (
	"bufio"
	"net"
	"strings"

	"github.com/codecrafters-io/redis-starter-go/internal/core"
)

func handleConn(conn net.Conn) {
	defer conn.Close()

	r := bufio.NewReader(conn)
	w := bufio.NewWriter(conn)

	for {
		args, err := core.ReadCommand(r)
		if err != nil {
			return
		}
		if len(args) == 0 {
			continue
		}

		var payload []byte
		switch strings.ToUpper(args[0]) {
		case "PING":
			payload = core.WriteSimpleString("PONG")
		default:
			payload = core.WriteError("ERR unknown command '" + args[0] + "'")
		}

		if _, err := w.Write(payload); err != nil {
			return
		}
		if err := w.Flush(); err != nil {
			return
		}
	}
}
