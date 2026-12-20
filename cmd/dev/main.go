package main

import (
	"context"
	"fmt"
	"io"
	"os"

	"fort-hamilton.sppamlitte.us/internal/dev/homepage"
	"fort-hamilton.sppamlitte.us/internal/dev/packages"
	"fort-hamilton.sppamlitte.us/internal/dev/release"
)

func main() { os.Exit(run(context.Background(), os.Args[1:], os.Stderr)) }

func run(ctx context.Context, args []string, stderr io.Writer) int {
	var err error
	switch {
	case len(args) == 2 && args[0] == "stage-homepage" && args[1] != "":
		err = homepage.Stage(ctx, "docs", args[1])
	case len(args) == 1 && args[0] == "check-packages":
		err = packages.Check(ctx, "")
	case len(args) == 2 && args[0] == "check-packages" && args[1] != "":
		err = packages.Check(ctx, args[1])
	case len(args) == 1 && args[0] == "verify-apt":
		err = release.Verify(ctx, "")
	case len(args) == 2 && args[0] == "verify-apt" && args[1] != "":
		err = release.Verify(ctx, args[1])
	case len(args) == 1 && args[0] == "promote-apt":
		err = release.Promote(ctx, nil)
	case len(args) == 3 && args[0] == "promote-apt" && args[1] == "--confirm":
		err = release.Promote(ctx, &args[2])
	default:
		_, _ = fmt.Fprintln(stderr, `Usage: dev stage-homepage NEW_DIRECTORY
       dev check-packages [TAG]
       dev verify-apt [CLOUDSMITH_DEB]
       dev promote-apt [--confirm TAG]`)
		return 2
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, args[0]+":", err)
		return 1
	}
	return 0
}
