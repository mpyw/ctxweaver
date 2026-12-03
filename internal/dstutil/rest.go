package dstutil

import (
	"github.com/dave/dst"
)

// RestIdent is the placeholder the template's rest function renders as the
// last argument of a call. It marks the arguments a user may add after the
// template's own: matching ignores them, and an update keeps them.
const RestIdent = "__ctxweaver_rest__"

// isRestArg reports whether e is the rest placeholder.
//
//declscope:shared // matchers.go reads the placeholder when it compares calls
func isRestArg(e dst.Expr) bool {
	ident, ok := e.(*dst.Ident)
	return ok && ident.Name == RestIdent && ident.Path == ""
}

// fillRests replaces each rest placeholder in stmts with the arguments
// recorded for its call, or with nothing when none were recorded.
//
//declscope:shared // stmt.go fills the placeholders of what it inserts or updates
func fillRests(stmts []dst.Stmt, rests map[*dst.CallExpr][]dst.Expr) {
	for _, stmt := range stmts {
		dst.Inspect(stmt, func(n dst.Node) bool {
			call, ok := n.(*dst.CallExpr)
			if !ok || len(call.Args) == 0 || !isRestArg(call.Args[len(call.Args)-1]) {
				return true
			}
			call.Args = append(call.Args[:len(call.Args)-1], rests[call]...)
			return true
		})
	}
}
