// Command npcpack converts the private CT0 NPC definitions to a deterministic JSON snapshot.
package main

import (
	"fmt"
	"l2solo/internal/gamedata"
	"os"
)

func main() {
	data, err := gamedata.ConvertNPCs(os.Getenv("CT0_DATAPACK"))
	if err == nil {
		_, err = os.Stdout.Write(data)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
