package main

import (
	"fmt"
	"net"
	"os"

	"github.com/codecrafters-io/redis-starter-go/internal/config"
)

func main() {
	l, err := net.Listen(config.ConnectionProtocol, config.FullHostPort)
	if err != nil {
		fmt.Printf("Failed to bind to port %d\n", config.Port)
		os.Exit(1)
	}
	defer l.Close()

	for {
		conn, err := l.Accept()
		if err != nil {
			fmt.Printf("Error accepting connection: %v\n", err)
			continue
		}
		go handleConn(conn)
	}
}
