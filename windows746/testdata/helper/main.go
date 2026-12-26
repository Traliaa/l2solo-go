package main

import (
	"os"
	"time"
)

func main() {
	time.Sleep(250 * time.Millisecond)
	if len(os.Args) != 2 || os.WriteFile("done.txt", []byte(os.Args[1]), 0600) != nil {
		os.Exit(1)
	}
}
