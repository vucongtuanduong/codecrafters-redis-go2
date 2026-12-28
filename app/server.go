package main

import (
	"io"

	"github.com/codecrafters-io/redis-starter-go/internal/constant"
	"github.com/codecrafters-io/redis-starter-go/internal/core"
)

func responseRw(eval *core.Evaluator, cmd *core.KVCmd, rw io.Writer) {
	res, err := eval.Eval(cmd)
	if err != nil {
		responseErrorRw(err, rw)
		return
	}
	_, _ = rw.Write(res)
}

func responseErrorRw(err error, rw io.Writer) {
	_, _ = rw.Write([]byte("-" + err.Error() + constant.RespTerminator))
}
