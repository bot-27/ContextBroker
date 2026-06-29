package parser

import (
	"go/ast"
	"go/token"
)

// ExtractCalls walks a function body's AST and returns all CallInfo entries.
// It handles:
//   - Direct calls:     foo()         → callee "foo"
//   - Selector calls:   pkg.Bar()     → callee "pkg.Bar"
//   - Method calls:     obj.Method()  → callee "obj.Method"
//   - Nested calls:     foo(bar())    → both "foo" and "bar"
//   - Chained calls:    a.B().C()     → "a.B" and "C" (best-effort)
func ExtractCalls(fset *token.FileSet, callerName string, body *ast.BlockStmt) []CallInfo {
	if body == nil {
		return nil
	}

	var calls []CallInfo

	ast.Inspect(body, func(n ast.Node) bool {
		callExpr, ok := n.(*ast.CallExpr)
		if !ok {
			return true // keep walking
		}

		callee := resolveCallee(callExpr.Fun)
		if callee == "" {
			return true // unresolvable call (e.g., function literal)
		}

		calls = append(calls, CallInfo{
			CallerName: callerName,
			CalleeName: callee,
			Line:       fset.Position(callExpr.Pos()).Line,
		})

		return true // continue to find nested calls in arguments
	})

	return calls
}

// resolveCallee extracts the callee name from a call expression's Fun node.
func resolveCallee(expr ast.Expr) string {
	switch fn := expr.(type) {
	case *ast.Ident:
		// Direct call: foo()
		return fn.Name

	case *ast.SelectorExpr:
		// Selector call: pkg.Func() or obj.Method()
		prefix := resolveCalleePrefix(fn.X)
		if prefix != "" {
			return prefix + "." + fn.Sel.Name
		}
		return fn.Sel.Name

	case *ast.ParenExpr:
		// Parenthesized expression: (foo)()
		return resolveCallee(fn.X)

	default:
		// Function literals, type conversions, index expressions, etc.
		// — not meaningful as "callee names" for our dependency graph.
		return ""
	}
}

// resolveCalleePrefix extracts the prefix part of a selector expression.
// For pkg.Func(), this returns "pkg".
// For a.B().C(), the prefix of C is the call a.B() which we can't name simply,
// so we return "" and only capture "C".
func resolveCalleePrefix(expr ast.Expr) string {
	switch x := expr.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.SelectorExpr:
		// Nested selector: a.B.C — build the full dotted path
		prefix := resolveCalleePrefix(x.X)
		if prefix != "" {
			return prefix + "." + x.Sel.Name
		}
		return x.Sel.Name
	default:
		// Call expression or something else as the receiver
		return ""
	}
}
