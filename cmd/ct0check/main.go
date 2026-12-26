// Command ct0check validates an operator-provided CT0 data directory offline.
package main

import (
	"encoding/json"
	"fmt"
	"l2solo/internal/interlude"
	"os"
)

func main() {
	report, err := interlude.CheckPack(os.Getenv("CT0_DATAPACK"), os.Getenv("GEODATA_DIR"))
	if err == nil {
		err = json.NewEncoder(os.Stdout).Encode(report)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
