package main

import (
	"bufio"
	"io"
	"net"

	"github.com/codecrafters-io/redis-starter-go/internal/constant"
	"github.com/codecrafters-io/redis-starter-go/internal/core"
)

func responseRw(cmd *core.KVCmd, rw io.ReadWriter) {
	if err := core.EvalAndResponse(cmd, rw); err != nil {
		responseErrorRw(err, rw)
	}
}

func responseErrorRw(err error, rw io.ReadWriter) {
	rw.Write([]byte("-" + err.Error() + constant.RespTerminator))
}

func handleConn(conn net.Conn) {
	defer conn.Close()

	r := bufio.NewReader(conn)
	for {
		cmd, err := core.ReadCommand(r)
		if err != nil {
			return
		}
		responseRw(cmd, conn)
	}
}
