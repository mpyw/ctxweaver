// Command ctxweaver weaves statements into context-aware functions.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/mpyw/ctxweaver/examples"
	"github.com/mpyw/ctxweaver/internal"
	"github.com/mpyw/ctxweaver/pkg/config"
	"github.com/mpyw/ctxweaver/pkg/processor"
	"github.com/mpyw/ctxweaver/pkg/template"
)

// Color helper functions for stdout and stderr
func co(color string) string { return internal.StdoutColor(color) }
func ce(color string) string { return internal.StderrColor(color) }

// options holds the flags of one apply or remove run.
type options struct {
	configFile string
	patterns   []string
	dryRun     bool
	verbose    bool
	silent     bool
	// test overrides the config's test when testSet is set.
	test    bool
	testSet bool
	remove  bool
	noHooks bool
}

func main() {
	os.Exit(mainExit(os.Args, os.Stderr))
}

// mainExit runs args, prints an error to stderr, and returns the exit code.
func mainExit(args []string, stderr io.Writer) int {
	if err := run(context.Background(), args); err != nil {
		_, _ = fmt.Fprintf(stderr, "%sctxweaver: %v%s\n", ce(internal.ColorRed), err, ce(internal.ColorReset))
		return 1
	}
	return 0
}

// run runs the command line args, whose first element is the program name.
func run(ctx context.Context, args []string) error {
	return newCommand().Run(ctx, args)
}

// defaultConfigFile is where ctxweaver reads its config, and where init writes
// one, unless --config says otherwise.
const defaultConfigFile = "ctxweaver.yaml"

// newCommand builds the command line: global flags on the root, and apply,
// remove and init below it. The root runs apply, so "ctxweaver ./..." is
// "ctxweaver apply ./...".
func newCommand() *cli.Command {
	// weaveFlags are the flags of apply and remove. The root takes them too,
	// as it runs apply. They are local, so init does not take them.
	weaveFlags := func() []cli.Flag {
		return []cli.Flag{
			&cli.BoolFlag{Name: "dry-run", Aliases: []string{"n"}, Usage: "print the result without writing files", Local: true},
			&cli.BoolWithInverseFlag{Name: "test", Usage: "process test files (*_test.go), in place of test in the config", Local: true},
		}
	}
	weave := func(remove bool) cli.ActionFunc {
		return func(_ context.Context, cmd *cli.Command) error {
			return weaveRun(&options{
				configFile: cmd.String("config"),
				patterns:   cmd.Args().Slice(),
				dryRun:     cmd.Bool("dry-run"),
				verbose:    cmd.Bool("verbose"),
				silent:     cmd.Bool("silent"),
				test:       cmd.Bool("test"),
				testSet:    cmd.IsSet("test"),
				remove:     remove,
				noHooks:    cmd.Bool("no-hooks"),
			})
		}
	}
	return &cli.Command{
		Name:      "ctxweaver",
		Usage:     "weave statements into functions that take a context",
		ArgsUsage: "[packages...]",
		Description: "Without a command, ctxweaver runs apply.\n" +
			"Packages are go list patterns, such as ./... . Without them, packages.patterns in the config is used.",
		Flags: append([]cli.Flag{
			&cli.StringFlag{Name: "config", Aliases: []string{"c"}, Value: defaultConfigFile, Usage: "path to the config file. init writes it there"},
			&cli.BoolFlag{Name: "verbose", Aliases: []string{"v"}, Usage: "print each file processed"},
			&cli.BoolFlag{Name: "silent", Aliases: []string{"s"}, Usage: "print nothing but errors and warnings"},
			&cli.BoolFlag{Name: "no-hooks", Usage: "skip the pre and post hooks of the config"},
		}, weaveFlags()...),
		Action: weave(false),
		Commands: []*cli.Command{
			{
				Name:      "apply",
				Usage:     "insert or update the statements, and write the package files",
				ArgsUsage: "[packages...]",
				Flags:     weaveFlags(),
				Action:    weave(false),
			},
			{
				Name:      "remove",
				Usage:     "remove the statements, and the package files nothing uses any more",
				ArgsUsage: "[packages...]",
				Flags:     weaveFlags(),
				Action:    weave(true),
			},
			{
				Name:      "init",
				Usage:     "write the example config of a provider: " + strings.Join(examples.Providers(), ", "),
				ArgsUsage: "<" + strings.Join(examples.Providers(), "|") + ">",
				Action: func(_ context.Context, cmd *cli.Command) error {
					return initRun(cmd.Args().Slice(), cmd.String("config"), cmd.Bool("silent"))
				},
			},
		},
	}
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
		fmt.Printf("%s✓%s wrote %s from the %s example\n", co(internal.ColorGreen), co(internal.ColorReset), path, args[0])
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

// getPatterns returns the package patterns from CLI args or config.
func getPatterns(args []string, cfg *config.Config) ([]string, error) {
	patterns := args
	if len(patterns) == 0 {
		patterns = cfg.Packages.Patterns
	}
	if len(patterns) == 0 {
		return nil, fmt.Errorf("no patterns specified: use command line args or packages.patterns in config")
	}
	return patterns, nil
}

// createProcessor creates a new processor with the given configuration.
func createProcessor(cfg *config.Config, tmpl *template.Template, opts *options) (*processor.Processor, error) {
	carriers, err := processor.WithCarriers(cfg.Carriers)
	if err != nil {
		return nil, fmt.Errorf("failed to load carriers: %w", err)
	}
	packageFiles, err := processor.WithPackageFiles(cfg.PackageFiles)
	if err != nil {
		return nil, fmt.Errorf("failed to load package files: %w", err)
	}
	return processor.New(
		config.NewCarrierRegistry(),
		tmpl,
		cfg.Imports,
		carriers,
		packageFiles,
		processor.WithTest(cfg.Test),
		processor.WithDryRun(opts.dryRun),
		processor.WithVerbose(opts.verbose && !opts.silent),
		processor.WithRemove(opts.remove),
		processor.WithPackageRegexps(cfg.Packages.Regexps),
		processor.WithFunctions(cfg.Functions),
	), nil
}

// printHeader prints the ctxweaver execution header.
func printHeader(patterns []string, remove, silent bool) {
	if silent {
		return
	}
	action := "weaving"
	if remove {
		action = "removing"
	}
	fmt.Printf("%s▶ ctxweaver%s %s%s %s%s\n", co(internal.ColorCyan), co(internal.ColorReset), co(internal.ColorDim), action, strings.Join(patterns, " "), co(internal.ColorReset))
}

// reportResults prints the processing results and returns an error if there were any.
func reportResults(result *processor.ProcessResult, verbose, dryRun, silent bool) error {
	if !silent {
		if verbose || dryRun {
			fmt.Printf("  Files processed: %d\n", result.FilesProcessed)
			fmt.Printf("  Files modified: %d\n", result.FilesModified)
			if result.FilesHeld > 0 {
				fmt.Printf("  Files not rewritten due to directive warnings: %d\n", result.FilesHeld)
			}
		} else {
			held := ""
			if result.FilesHeld > 0 {
				held = fmt.Sprintf(", %d not rewritten due to directive warnings", result.FilesHeld)
			}
			fmt.Printf("  %s✓%s %d files processed, %d modified%s\n", co(internal.ColorGreen), co(internal.ColorReset), result.FilesProcessed, result.FilesModified, held)
		}
	}
	for _, w := range result.Warnings {
		fmt.Fprintf(os.Stderr, "%swarning:%s %s\n", ce(internal.ColorYellow), ce(internal.ColorReset), w)
	}
	if len(result.Errors) > 0 {
		fmt.Fprintln(os.Stderr, "Errors:")
		for _, e := range result.Errors {
			fmt.Fprintf(os.Stderr, "  %v\n", e)
		}
		return fmt.Errorf("%d error(s) occurred", len(result.Errors))
	}
	return nil
}

// weaveRun runs apply, or remove when opts.remove is set.
func weaveRun(opts *options) error {

	cfg, err := config.LoadConfig(opts.configFile)
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	if opts.testSet {
		cfg.Test = opts.test
	}

	patterns, err := getPatterns(opts.patterns, cfg)
	if err != nil {
		return err
	}

	tmplContent, err := cfg.Template.Content()
	if err != nil {
		return fmt.Errorf("failed to get template: %w", err)
	}

	if !opts.noHooks && len(cfg.Hooks.Pre) > 0 {
		if err := runHooks("pre", cfg.Hooks.Pre, opts.silent); err != nil {
			return err
		}
	}

	tmpl, err := template.Parse(tmplContent)
	if err != nil {
		return fmt.Errorf("failed to parse template: %w", err)
	}

	proc, err := createProcessor(cfg, tmpl, opts)
	if err != nil {
		return err
	}
	printHeader(patterns, opts.remove, opts.silent)

	result, err := proc.Process(patterns)
	if err != nil {
		return err
	}

	if err := reportResults(result, opts.verbose, opts.dryRun, opts.silent); err != nil {
		return err
	}

	if !opts.noHooks && len(cfg.Hooks.Post) > 0 {
		if err := runHooks("post", cfg.Hooks.Post, opts.silent); err != nil {
			return err
		}
	}

	return nil
}

// runHooks executes a list of shell commands sequentially.
// If any command fails (non-zero exit code), execution stops and an error is returned.
func runHooks(phase string, commands []string, silent bool) error {
	if !silent {
		fmt.Printf("%s▶ %s%s\n", co(internal.ColorYellow), phase, co(internal.ColorReset))
	}

	for _, cmdStr := range commands {
		if !silent {
			fmt.Printf("  %s$ %s%s\n", co(internal.ColorDim), cmdStr, co(internal.ColorReset))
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
