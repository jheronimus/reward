package main

import (
	"fmt"
	"os"

	"reward/rom"
	"reward/tui"
)

func main() {
	if len(os.Args) != 2 || os.Args[1] == "-h" || os.Args[1] == "--help" {
		fmt.Println(`reward - Award BIOS 4.50/4.51 Vendor Settings Toolkit

Usage:
  reward <path-to-bios.bin>    Launch interactive Award BIOS setup editor`)
		os.Exit(1)
	}

	romPath := os.Args[1]
	r, err := rom.Open(romPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error loading ROM: %v\n", err)
		os.Exit(1)
	}

	if err := tui.Run(r, romPath); err != nil {
		fmt.Fprintf(os.Stderr, "TUI error: %v\n", err)
		os.Exit(1)
	}
}
