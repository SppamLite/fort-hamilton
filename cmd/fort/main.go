package main

import (
	"fmt"
	"os"
)

const usage = `Fort Hamilton — Your secrets. Your machine.

Usage: fort [--help | --version]

Development scaffold. The interactive editor and container launcher are not yet available.`

func main() {
	switch {
	case len(os.Args) == 1, len(os.Args) == 2 && (os.Args[1] == "--help" || os.Args[1] == "-h"):
		fmt.Println(usage)
	case len(os.Args) == 2 && os.Args[1] == "--version":
		fmt.Println("fort (development)")
	default:
		fmt.Fprintln(os.Stderr, "fort: unsupported arguments; see fort --help")
		os.Exit(2)
	}
}
