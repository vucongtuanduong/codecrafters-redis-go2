package config

import "fmt"

var Host = "0.0.0.0"
var Port = 6379
var MaxConnection = 1024
var ConnectionProtocol = "tcp"
var FullHostPort = fmt.Sprintf("%s:%d", Host, Port)
