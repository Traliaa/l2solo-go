// Command relief makes a private terrain layer from the operator's Interlude geodata.
package main

import (
	"l2solo/internal/interlude"
	"log"
	"os"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: relief GEODATA_DIR > relief.jpg")
	}
	if err := interlude.DrawRelief(os.Stdout, os.Args[1]); err != nil {
		log.Fatal(err)
	}
}
