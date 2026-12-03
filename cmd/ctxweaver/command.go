package main

import (
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/mpyw/ctxweaver/examples"
)

// commandDefaultConfigFile is where ctxweaver reads its config, and where init writes
// one, unless --config says otherwise.
const commandDefaultConfigFile = "ctxweaver.yaml"

// newCommand builds the command line: global flags on the root, and apply,
// remove and init below it. The root runs apply, so "ctxweaver ./..." is
// "ctxweaver apply ./...".
//
//declscope:shared // main.go runs it
func newCommand() *cli.Command {
	return &cli.Command{
		Name:      "ctxweaver",
		Usage:     "weave statements into functions that take a context",
		ArgsUsage: "[packages...]",
		Description: "Without a command, ctxweaver runs apply.\n" +
			"Packages are go list patterns, such as ./... . Without them, packages.patterns in the config is used.",
		Flags: append([]cli.Flag{
			&cli.StringFlag{Name: "config", Aliases: []string{"c"}, Value: commandDefaultConfigFile, Usage: "path to the config file. init writes it there"},
			&cli.BoolFlag{Name: "verbose", Aliases: []string{"v"}, Usage: "print each file processed"},
			&cli.BoolFlag{Name: "silent", Aliases: []string{"s"}, Usage: "print nothing but errors and warnings"},
			&cli.BoolFlag{Name: "no-hooks", Usage: "skip the pre and post hooks of the config"},
		}, weaveFlags()...),
		Action: weaveAction(false),
		Commands: []*cli.Command{
			{
				Name:      "apply",
				Usage:     "insert or update the statements, and write the package files",
				ArgsUsage: "[packages...]",
				Flags:     weaveFlags(),
				Action:    weaveAction(false),
			},
			{
				Name:      "remove",
				Usage:     "remove the statements, and the package files nothing uses any more",
				ArgsUsage: "[packages...]",
				Flags:     weaveFlags(),
				Action:    weaveAction(true),
			},
			{
				Name:      "init",
				Usage:     "write the example config of a provider: " + strings.Join(examples.Providers(), ", "),
				ArgsUsage: "<" + strings.Join(examples.Providers(), "|") + ">",
				Action:    initAction,
			},
		},
	}
}
