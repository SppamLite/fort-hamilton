package main

import (
	"context"
	"fmt"
	"os"
)

func main() {
	var tag string
	switch {
	case len(os.Args) == 1:
	case len(os.Args) == 2 && os.Args[1] != "":
		tag = os.Args[1]
	default:
		_, _ = fmt.Fprintln(os.Stderr, "Usage: packages [TAG]")
		os.Exit(2)
	}
	if err := Check(context.Background(), tag); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "check-packages:", err)
		os.Exit(1)
	}
}
