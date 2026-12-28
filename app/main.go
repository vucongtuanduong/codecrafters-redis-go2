package main

import (
	"fmt"
	"os"
)

func main() {
	if err := runEventLoop(); err != nil {
		fmt.Printf("Server error: %v\n", err)
		os.Exit(1)
	}
}
