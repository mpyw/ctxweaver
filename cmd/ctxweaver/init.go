package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/mpyw/ctxweaver/examples"
	"github.com/mpyw/ctxweaver/internal"
)

// initAction runs init with the arguments and flags of cmd.
//
//declscope:shared // command.go gives it to init
func initAction(_ context.Context, cmd *cli.Command) error {
	return initRun(cmd.Args().Slice(), cmd.String("config"), cmd.Bool("silent"))
}

// initRun writes the example config of the provider in args to path. It never
// overwrites a file.
func initRun(args []string, path string, silent bool) error {
	providers := strings.Join(examples.Providers(), ", ")
	if len(args) != 1 {
		return fmt.Errorf("init takes one provider: %s", providers)
	}
	data, ok := examples.Config(args[0])
	if !ok {
		return fmt.Errorf("unknown provider %q: choose one of %s", args[0], providers)
	}
	err := initWriteNew(path, data)
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("%s already exists: remove it, or pass --config to write elsewhere", path)
	}
	if err != nil {
		return err
	}
	if !silent {
		fmt.Printf("%s✓%s wrote %s from the %s example\n", colorOut(internal.ColorGreen), colorOut(internal.ColorReset), path, args[0])
	}
	return nil
}

// initWriteNew writes data to a new file at path. O_EXCL fails when the file
// exists, so a config is never overwritten, even one written between a check
// and the write.
func initWriteNew(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Close())
}
