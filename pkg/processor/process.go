package processor

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/scanner"
	"go/token"
	"os"
	"slices"
	"strings"

	"github.com/dave/dst/decorator"
	"github.com/dave/dst/decorator/resolver/guess"
	"golang.org/x/tools/go/ast/astutil"
	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/imports"

	"github.com/mpyw/ctxweaver/internal/directive"
)

// Process processes the given package patterns.
func (p *Processor) Process(patterns []string) (*ProcessResult, error) {
	cfg := &packages.Config{
		Mode: packages.NeedName |
			packages.NeedFiles |
			packages.NeedSyntax |
			packages.NeedTypes |
			packages.NeedTypesInfo |
			packages.NeedImports,
		Tests: p.test,
	}

	pkgs, err := packages.Load(cfg, patterns...)
	if err != nil {
		return nil, fmt.Errorf("failed to load packages: %w", err)
	}

	result := &ProcessResult{}
	warned := make(map[string]bool)
	held := make(map[string]bool)
	dirs := make(packageFileDirs)

	for _, pkg := range pkgs {
		if len(pkg.Errors) > 0 {
			for _, e := range pkg.Errors {
				result.Errors = append(result.Errors, fmt.Errorf("package %s: %v", pkg.PkgPath, e))
			}
			continue
		}

		// Check if package should be excluded by regex patterns
		if !p.shouldProcessPackage(pkg.PkgPath) {
			if p.verbose {
				fmt.Printf("excluded: %s\n", pkg.PkgPath)
			}
			continue
		}

		// Create decorator once per package for efficient type-resolved DST conversion
		dec := decorator.NewDecoratorFromPackage(pkg)

		for _, file := range pkg.Syntax {
			// Get filename from the token.File (more reliable than index-based
			// access). Position().Filename would follow a //line directive
			// above the package clause and name a file that is not on disk.
			tf := pkg.Fset.File(file.Pos())
			if tf == nil {
				continue
			}
			filename := tf.Name()

			if !p.shouldProcessFile(filename) {
				continue
			}

			result.FilesProcessed++

			// A file can belong to more than one package when tests are
			// loaded, so each warning and each file is counted once.
			warnings := processDirectiveWarnings(pkg.Fset, file)
			for _, w := range warnings {
				if !warned[w] {
					warned[w] = true
					result.Warnings = append(result.Warnings, w)
				}
			}
			// ctxweaver cannot tell what a directive it does not read was
			// meant to do, so it leaves the file as it is.
			frozen := len(warnings) > 0
			if frozen && !held[filename] {
				held[filename] = true
				result.FilesHeld++
			}

			woven, holds, err := p.processFile(pkg, dec, file, filename, frozen)
			if err != nil {
				result.Errors = append(result.Errors, fmt.Errorf("%s: %w", filename, err))
				continue
			}
			// The package files go first. goimports would otherwise
			// resolve a name they declare, such as tracer, to some package
			// of that name.
			if len(p.packageFiles) > 0 {
				p.packageFileNote(dirs, pkg, filename, holds, result)
			}
			if woven == nil {
				continue
			}
			if err := p.processWrite(filename, woven); err != nil {
				result.Errors = append(result.Errors, fmt.Errorf("%s: %w", filename, err))
				continue
			}

			result.FilesModified++
			if p.verbose {
				fmt.Printf("modified: %s\n", filename)
			}
		}
	}

	if len(p.packageFiles) > 0 {
		p.packageFileFinish(dirs, result)
	}

	return result, nil
}

// shouldProcessPackage checks if the package path passes the regex filters.
func (p *Processor) shouldProcessPackage(pkgPath string) bool {
	return p.pkgRegexps.Match(pkgPath)
}

func (p *Processor) shouldProcessFile(filename string) bool {
	// Skip test files if not enabled
	if !p.test && strings.HasSuffix(filename, "_test.go") {
		return false
	}
	// Skip testdata directories (convention for test fixtures)
	if strings.Contains(filename, "/testdata/") || strings.Contains(filename, "\\testdata\\") {
		return false
	}
	return true
}

// processDirectiveWarnings returns a warning for each comment in the file
// that is addressed to ctxweaver but is not a directive it reads, prefixed with
// its file:line position on disk. A //line directive does not change that
// position. A file with a warning is not rewritten. Generated files are not
// processed, so they are not checked.
func processDirectiveWarnings(fset *token.FileSet, file *ast.File) []string {
	if ast.IsGenerated(file) {
		return nil
	}
	var warnings []string
	for _, group := range file.Comments {
		for _, c := range group.List {
			if problem := directive.Problem(c.Text); problem != "" {
				pos := fset.PositionFor(c.Slash, false)
				warnings = append(warnings, fmt.Sprintf("%s:%d: %s", pos.Filename, pos.Line, problem))
			}
		}
	}
	return warnings
}

// processFile weaves one file. It returns the woven source, or nil when the
// file does not change, and reports whether the file holds the statement
// afterwards. A frozen file is only read, as is one with a file-level skip
// directive.
func (p *Processor) processFile(pkg *packages.Package, dec *decorator.Decorator, astFile *ast.File, filename string, frozen bool) (woven []byte, holds bool, err error) {
	// Skip generated files (files with "// Code generated" comment)
	if ast.IsGenerated(astFile) {
		return nil, false, nil
	}

	// Convert to DST using type-resolved decorator (sets dst.Ident.Path automatically)
	df, err := dec.DecorateFile(astFile)
	if err != nil {
		return nil, false, fmt.Errorf("failed to decorate file: %w", err)
	}

	frozen = frozen || directive.HasSkipDirective(df.Decorations())

	// Process functions
	modified, holds, err := p.processCandidates(df, pkg.PkgPath, frozen)
	if err != nil {
		return nil, false, err
	}
	if !modified {
		return nil, holds, nil
	}

	// Convert back to AST using package import info. Resolving from
	// packages.Package.Imports avoids additional packages.Load calls while
	// providing accurate package names.
	resolver := make(map[string]string, len(pkg.Imports))
	for path, imported := range pkg.Imports {
		resolver[path] = imported.Name
	}
	restorer := decorator.NewRestorerWithImports(pkg.PkgPath, guess.WithMap(resolver))
	f, err := restorer.RestoreFile(df)
	if err != nil {
		return nil, false, fmt.Errorf("failed to restore file: %w", err)
	}
	fset := restorer.Fset

	// Add imports
	for _, imp := range p.imports {
		astutil.AddImport(fset, f, imp)
	}

	// Format
	var buf bytes.Buffer
	if err := format.Node(&buf, fset, f); err != nil {
		return nil, false, fmt.Errorf("failed to format file: %w", err)
	}
	return processLineDirectives(pkg.Fset, astFile, buf.Bytes()), holds, nil
}

// processWrite cleans up the imports of the woven source, then writes it to
// filename unless this is a dry run.
func (p *Processor) processWrite(filename string, woven []byte) error {
	// Clean up unused imports using goimports
	// This handles the case where template changes make old imports unused
	result, err := imports.Process(filename, woven, &imports.Options{
		Comments:   true,
		TabIndent:  true,
		TabWidth:   8,
		FormatOnly: false, // Run full goimports (add missing + remove unused)
	})
	if err != nil {
		// If goimports fails, use the formatted output without cleanup
		result = woven
	}

	if p.dryRun {
		return nil
	}
	if err := os.WriteFile(filename, result, 0o644); err != nil {
		return fmt.Errorf("failed to write file: %w", err)
	}
	return nil
}

// processLineDirectives moves each //line directive of orig back to column 1
// in src, the formatted output. A //line comment is a directive only at column
// 1, but the dst restorer gives comments new positions, so go/printer indents
// the ones inside function bodies. Output comments are paired with the
// original ones in order by text, so a //line comment the weave added or
// dropped does not shift the others. A /*line*/ directive works at any column,
// and gofmt indents it too, so it is left as printed.
func processLineDirectives(fset *token.FileSet, orig *ast.File, src []byte) []byte {
	const linePrefix = "//line "
	type lineComment struct {
		text      string
		directive bool
	}
	var want []lineComment
	hasDirective := false
	for _, group := range orig.Comments {
		for _, c := range group.List {
			if strings.HasPrefix(c.Text, linePrefix) {
				atColumn1 := fset.PositionFor(c.Slash, false).Column == 1
				want = append(want, lineComment{text: c.Text, directive: atColumn1})
				hasDirective = hasDirective || atColumn1
			}
		}
	}
	if !hasDirective {
		return src
	}

	// The scanner reads comments only, so text in strings is never touched.
	var s scanner.Scanner
	tf := token.NewFileSet().AddFile("", -1, len(src))
	s.Init(tf, src, nil, scanner.ScanComments)
	var cuts [][2]int // indentation before a directive: [line start, comment start)
	next := 0
	for {
		pos, tok, lit := s.Scan()
		if tok == token.EOF {
			break
		}
		if tok != token.COMMENT || !strings.HasPrefix(lit, linePrefix) {
			continue
		}
		i := slices.IndexFunc(want[next:], func(c lineComment) bool { return c.text == lit })
		if i < 0 {
			continue
		}
		matched := want[next+i]
		next += i + 1
		if !matched.directive {
			continue
		}
		off := tf.Offset(pos)
		start := bytes.LastIndexByte(src[:off], '\n') + 1
		if start < off && len(bytes.TrimLeft(src[start:off], " \t")) == 0 {
			cuts = append(cuts, [2]int{start, off})
		}
	}
	if len(cuts) == 0 {
		return src
	}

	out := make([]byte, 0, len(src))
	prev := 0
	for _, c := range cuts {
		out = append(out, src[prev:c[0]]...)
		prev = c[1]
	}
	return append(out, src[prev:]...)
}
