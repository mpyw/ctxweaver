package main

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/mpyw/ctxweaver/internal"
)

// hookRun executes a list of shell commands sequentially.
// If any command fails (non-zero exit code), execution stops and an error is returned.
//
//declscope:shared // weave.go runs the hooks before and after a run
func hookRun(phase string, commands []string, silent bool) error {
	if !silent {
		fmt.Printf("%s▶ %s%s\n", colorOut(internal.ColorYellow), phase, colorOut(internal.ColorReset))
	}

	for _, cmdStr := range commands {
		if !silent {
			fmt.Printf("  %s$ %s%s\n", colorOut(internal.ColorDim), cmdStr, colorOut(internal.ColorReset))
		}

		cmd := exec.Command("sh", "-c", cmdStr)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr

		if err := cmd.Run(); err != nil {
			return fmt.Errorf("%s hook failed: %s: %w", phase, cmdStr, err)
		}
	}

	return nil
}
