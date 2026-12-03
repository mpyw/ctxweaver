package processor

import (
	"fmt"
	"go/token"

	"github.com/dave/dst"

	"github.com/mpyw/ctxweaver/internal/directive"
	"github.com/mpyw/ctxweaver/pkg/carrier"
	"github.com/mpyw/ctxweaver/pkg/template"
)

// funcCandidate represents a validated function that has a context carrier.
// This struct captures the validated state after filtering, eliminating
// the need to re-validate in subsequent processing steps.
type funcCandidate struct {
	decl  *dst.FuncDecl
	match *carrier.MatchResult
	// frozen is set by a skip directive on the function. Its body is only
	// read, to tell whether it holds the statement.
	frozen bool
}

// processCandidates collects and processes the candidate functions in the DST
// file. It reports whether the file changed, and whether any function holds
// the statement afterwards. A frozen file is only read. Relies on
// dst.Ident.Path set by NewDecoratorFromPackage for import resolution.
//
// This is the entry point of the candidate pipeline: process.go hands each
// decorated file here.
//
//declscope:shared
func (p *Processor) processCandidates(df *dst.File, pkgPath string, frozen bool) (modified, holds bool, err error) {
	for _, c := range p.collectCandidates(df) {
		c.frozen = c.frozen || frozen
		m, h, err := p.processCandidate(c, df, pkgPath)
		if err != nil {
			return false, false, err
		}
		modified = modified || m
		holds = holds || h
	}
	return modified, holds, nil
}

// candidateMatchesFilter checks if a function matches the configured filter.
func (p *Processor) candidateMatchesFilter(decl *dst.FuncDecl) bool {
	if p.funcFilter == nil {
		return true
	}
	isMethod := decl.Recv != nil && len(decl.Recv.List) > 0
	// token.IsExported handles non-ASCII uppercase letters, unlike a byte-wise check.
	return p.funcFilter.Match(decl.Name.Name, isMethod, token.IsExported(decl.Name.Name))
}

// candidateFor matches the parameters of decl, in order, against registered
// carriers, and takes the first that matches. Returns nil if none matches.
func (p *Processor) candidateFor(decl *dst.FuncDecl) *funcCandidate {
	if decl.Type == nil || decl.Type.Params == nil {
		return nil
	}

	for _, param := range decl.Type.Params.List {
		if result := carrier.Match(param, p.registry); result != nil {
			return &funcCandidate{decl: decl, match: result}
		}
	}
	return nil
}

// collectCandidates traverses the DST file and collects all function candidates
// that have a context carrier and pass the configured filters.
func (p *Processor) collectCandidates(df *dst.File) []funcCandidate {
	var candidates []funcCandidate

	dst.Inspect(df, func(n dst.Node) bool {
		decl, ok := n.(*dst.FuncDecl)
		if !ok {
			return true
		}

		if decl.Body == nil || !p.candidateMatchesFilter(decl) {
			return true
		}

		if c := p.candidateFor(decl); c != nil {
			c.frozen = directive.HasSkipDirective(decl.Decorations())
			candidates = append(candidates, *c)
		}

		return true
	})

	return candidates
}

// processCandidate processes a single function candidate: renders the
// template, detects the required action, and applies it unless the candidate
// is frozen. It reports whether the body changed, and whether it holds the
// statement afterwards.
func (p *Processor) processCandidate(c funcCandidate, df *dst.File, pkgPath string) (modified, holds bool, err error) {
	vars := template.BuildVars(df, c.decl, pkgPath, c.match.Carrier, c.match.VarName)

	tmpl := p.tmpl
	if t, ok := p.carrierTmpls[c.match.Carrier.Key()]; ok {
		tmpl = t
	}

	rendered, err := tmpl.Render(vars)
	if err != nil {
		return false, false, fmt.Errorf("function %s: %w", c.decl.Name.Name, err)
	}

	action, err := p.detectAction(c.decl.Body, rendered)
	if err != nil {
		return false, false, fmt.Errorf("function %s: %w", c.decl.Name.Name, err)
	}

	holds = actionHolds(action, c.frozen)
	if c.frozen {
		return false, holds, nil
	}
	return action.Apply(c.decl.Body, rendered), holds, nil
}
