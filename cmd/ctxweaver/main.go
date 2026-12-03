// Command ctxweaver weaves statements into context-aware functions.
package main

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/mpyw/ctxweaver/internal"
)

func main() {
	os.Exit(mainExit(os.Args, os.Stderr))
}

// mainExit runs args, prints an error to stderr, and returns the exit code.
func mainExit(args []string, stderr io.Writer) int {
	if err := mainRun(context.Background(), args); err != nil {
		_, _ = fmt.Fprintf(stderr, "%sctxweaver: %v%s\n", colorErr(internal.ColorRed), err, colorErr(internal.ColorReset))
		return 1
	}
	return 0
}

// mainRun runs the command line args, whose first element is the program name.
func mainRun(ctx context.Context, args []string) error {
	return newCommand().Run(ctx, args)
}
