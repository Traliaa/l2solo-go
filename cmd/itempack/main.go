// Command itempack converts the private CT0 pack to a deterministic JSON snapshot.
package main

import (
	"fmt"
	"l2solo/internal/gamedata"
	"os"
)

func main() {
	data, err := gamedata.Convert(os.Getenv("CT0_DATAPACK"))
	if err == nil {
		_, err = os.Stdout.Write(data)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
