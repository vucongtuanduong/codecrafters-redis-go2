package constant

type RespType byte

const (
	// RESP2
	RespSimpleString RespType = '+'
	RespError        RespType = '-'
	RespInteger      RespType = ':'
	RespBulkString   RespType = '$'
	RespArray        RespType = '*'

	// RESP3
	RespNull           RespType = '_'
	RespBoolean        RespType = '#'
	RespDouble         RespType = ','
	RespBigNumber      RespType = '('
	RespBulkError      RespType = '!'
	RespVerbatimString RespType = '='
	RespMap            RespType = '%'
	RespAttribute      RespType = '|'
	RespSet            RespType = '~'
	RespPush           RespType = '>'
)
const (
	RespTerminator = "\r\n"
	RespR          = '\r'
)
