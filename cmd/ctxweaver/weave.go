package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/mpyw/ctxweaver/internal"
	"github.com/mpyw/ctxweaver/pkg/config"
	"github.com/mpyw/ctxweaver/pkg/processor"
	"github.com/mpyw/ctxweaver/pkg/template"
)

// weaveFlags are the flags of apply and remove. The root takes them too, as
// it runs apply. They are local, so init does not take them.
//
//declscope:shared // command.go gives them to the root, apply and remove
func weaveFlags() []cli.Flag {
	return []cli.Flag{
		&cli.BoolFlag{Name: "dry-run", Aliases: []string{"n"}, Usage: "print the result without writing files", Local: true},
		&cli.BoolWithInverseFlag{Name: "test", Usage: "process test files (*_test.go), in place of test in the config", Local: true},
	}
}

// weaveAction runs apply, or remove when remove is set, with the flags of cmd.
//
//declscope:shared // command.go gives it to the root, apply and remove
func weaveAction(remove bool) cli.ActionFunc {
	return func(_ context.Context, cmd *cli.Command) error {
		return weaveRun(&weaveOptions{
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

// weaveOptions holds the flags of one apply or remove run.
type weaveOptions struct {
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

// weavePatterns returns the package patterns from CLI args or config.
func weavePatterns(args []string, cfg *config.Config) ([]string, error) {
	patterns := args
	if len(patterns) == 0 {
		patterns = cfg.Packages.Patterns
	}
	if len(patterns) == 0 {
		return nil, fmt.Errorf("no patterns specified: use command line args or packages.patterns in config")
	}
	return patterns, nil
}

// weaveProcessor creates a new processor with the given configuration.
func weaveProcessor(cfg *config.Config, tmpl *template.Template, opts *weaveOptions) (*processor.Processor, error) {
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

// weaveHeader prints the ctxweaver execution header.
func weaveHeader(patterns []string, remove, silent bool) {
	if silent {
		return
	}
	action := "weaving"
	if remove {
		action = "removing"
	}
	fmt.Printf("%s▶ ctxweaver%s %s%s %s%s\n", colorOut(internal.ColorCyan), colorOut(internal.ColorReset), colorOut(internal.ColorDim), action, strings.Join(patterns, " "), colorOut(internal.ColorReset))
}

// weaveReport prints the processing results and returns an error if there were any.
func weaveReport(result *processor.ProcessResult, verbose, dryRun, silent bool) error {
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
			fmt.Printf("  %s✓%s %d files processed, %d modified%s\n", colorOut(internal.ColorGreen), colorOut(internal.ColorReset), result.FilesProcessed, result.FilesModified, held)
		}
	}
	for _, w := range result.Warnings {
		fmt.Fprintf(os.Stderr, "%swarning:%s %s\n", colorErr(internal.ColorYellow), colorErr(internal.ColorReset), w)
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
func weaveRun(opts *weaveOptions) error {
	cfg, err := config.LoadConfig(opts.configFile)
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	if opts.testSet {
		cfg.Test = opts.test
	}

	patterns, err := weavePatterns(opts.patterns, cfg)
	if err != nil {
		return err
	}

	tmplContent, err := cfg.Template.Content()
	if err != nil {
		return fmt.Errorf("failed to get template: %w", err)
	}

	if !opts.noHooks && len(cfg.Hooks.Pre) > 0 {
		if err := hookRun("pre", cfg.Hooks.Pre, opts.silent); err != nil {
			return err
		}
	}

	tmpl, err := template.Parse(tmplContent)
	if err != nil {
		return fmt.Errorf("failed to parse template: %w", err)
	}

	proc, err := weaveProcessor(cfg, tmpl, opts)
	if err != nil {
		return err
	}
	weaveHeader(patterns, opts.remove, opts.silent)

	result, err := proc.Process(patterns)
	if err != nil {
		return err
	}

	if err := weaveReport(result, opts.verbose, opts.dryRun, opts.silent); err != nil {
		return err
	}

	if !opts.noHooks && len(cfg.Hooks.Post) > 0 {
		if err := hookRun("post", cfg.Hooks.Post, opts.silent); err != nil {
			return err
		}
	}

	return nil
}
