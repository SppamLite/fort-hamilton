package main

import (
	"context"
	"fmt"
	"io"
	"os"

	"fort-hamilton.sppamlitte.us/internal/dev/homepage"
)

func main() { os.Exit(run(context.Background(), os.Args[1:], os.Stderr)) }

func run(ctx context.Context, args []string, stderr io.Writer) int {
	if len(args) != 2 || args[0] != "stage-homepage" || args[1] == "" {
		_, _ = fmt.Fprintln(stderr, "Usage: dev stage-homepage NEW_DIRECTORY")
		return 2
	}
	if err := homepage.Stage(ctx, "docs", args[1]); err != nil {
		_, _ = fmt.Fprintln(stderr, "stage-homepage:", err)
		return 1
	}
	return 0
}
