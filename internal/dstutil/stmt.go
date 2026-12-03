package dstutil

import (
	"go/parser"
	"go/token"
	"slices"

	"github.com/dave/dst"
	"github.com/dave/dst/decorator"
)

// InsertStatements inserts statements at the beginning of a function body.
func InsertStatements(body *dst.BlockStmt, stmtStr string) bool {
	stmts, err := ParseStatements(stmtStr)
	if err != nil || len(stmts) == 0 {
		return false
	}

	fillRests(stmts, nil)

	// Add empty line after the last inserted statement
	stmts[len(stmts)-1].Decorations().After = dst.EmptyLine

	// A comment at the top of the body, followed by a blank line, belongs to
	// the opening brace, as ["\n", "// comment"]. The blank line after it is
	// the next statement's Before. Move the comment to that statement, with
	// the blank line after the comment, so the inserted statements come first.
	if len(body.List) > 0 && len(body.Decs.Lbrace) > 0 {
		first := body.List[0].Decorations()
		start := slices.Clone(body.Decs.Lbrace)
		for len(start) > 0 && start[0] == "\n" {
			start = start[1:]
		}
		if first.Before == dst.EmptyLine {
			start = append(start, "\n")
		}
		first.Start = append(start, first.Start...)
		first.Before = dst.NewLine
		body.Decs.Lbrace = nil
	}

	body.List = append(stmts, body.List...)
	return true
}

// UpdateStatements updates statements starting at the given index.
// It replaces `count` statements with the parsed statements from stmtStr.
func UpdateStatements(body *dst.BlockStmt, index, count int, stmtStr string) bool {
	if index < 0 || index >= len(body.List) || count <= 0 || index+count > len(body.List) {
		return false
	}

	stmts, err := ParseStatements(stmtStr)
	if err != nil || len(stmts) == 0 {
		return false
	}

	// Each new statement takes the place of the old one at its position: it
	// keeps that statement's comments and spacing, and the arguments the user
	// added in place of each rest placeholder.
	for j, stmt := range stmts {
		var rests map[*dst.CallExpr][]dst.Expr
		if j < count {
			old := body.List[index+j]
			rests = matchRests(stmt, old)
			*stmt.Decorations() = *old.Decorations()
		}
		fillRests([]dst.Stmt{stmt}, rests)
	}

	// The last new statement keeps the spacing after the last old one
	stmts[len(stmts)-1].Decorations().After = body.List[index+count-1].Decorations().After

	// Replace: body.List[:index] + stmts + body.List[index+count:]
	body.List = slices.Concat(body.List[:index], stmts, body.List[index+count:])

	return true
}

// RemoveStatements removes `count` statements starting at the given index.
func RemoveStatements(body *dst.BlockStmt, index, count int) bool {
	if index < 0 || index >= len(body.List) || count <= 0 || index+count > len(body.List) {
		return false
	}

	// The statement after the removed ones takes the spacing before the first
	// of them. Otherwise the blank line that insertion put after them stays,
	// at the top of the body.
	if next := index + count; next < len(body.List) {
		body.List[next].Decorations().Before = body.List[index].Decorations().Before
	}

	body.List = slices.Delete(body.List, index, index+count)
	return true
}

// ParseStatements parses a statement string into DST statements.
// Supports multiple statements separated by newlines.
func ParseStatements(stmtStr string) ([]dst.Stmt, error) {
	// Wrap in a function to parse as statements
	src := "package p\nfunc f() {\n" + stmtStr + "\n}"

	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", src, parser.ParseComments)
	if err != nil {
		return nil, err
	}

	df, err := decorator.DecorateFile(fset, f)
	if err != nil {
		return nil, err
	}

	// Extract the statements from the function body
	funcDecl := df.Decls[0].(*dst.FuncDecl)
	if len(funcDecl.Body.List) == 0 {
		return nil, nil
	}

	return funcDecl.Body.List, nil
}
