package parser

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
)

// GoParser implements the Parser interface using Go's standard library
// go/parser and go/ast packages. Zero CGO, zero external dependencies.
type GoParser struct{}

// NewGoParser creates a new Go source code parser.
func NewGoParser() *GoParser {
	return &GoParser{}
}

// SupportedExtensions returns [".go"].
func (p *GoParser) SupportedExtensions() []string {
	return []string{".go"}
}

// Parse parses Go source code and extracts symbols and calls.
func (p *GoParser) Parse(filename string, src []byte) (*ParseResult, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, src, parser.ParseComments)
	if err != nil {
		// Return partial results on syntax errors — the AST may still
		// be partially valid and contain useful symbols.
		if file == nil {
			return nil, fmt.Errorf("parse %s: %w", filename, err)
		}
		// Fall through with the partially-parsed AST
	}

	result := &ParseResult{
		FilePath: filename,
	}

	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			sym := extractFuncDecl(fset, d, src)
			result.Symbols = append(result.Symbols, sym)

			// Extract calls from the function body
			if d.Body != nil {
				calls := ExtractCalls(fset, sym.Name, d.Body)
				result.Calls = append(result.Calls, calls...)
			}

		case *ast.GenDecl:
			syms := extractGenDecl(fset, d)
			result.Symbols = append(result.Symbols, syms...)
		}
	}

	return result, nil
}

// extractFuncDecl extracts a SymbolInfo from a function or method declaration.
func extractFuncDecl(fset *token.FileSet, fn *ast.FuncDecl, src []byte) SymbolInfo {
	sym := SymbolInfo{
		Name:      fn.Name.Name,
		StartLine: fset.Position(fn.Pos()).Line,
		EndLine:   fset.Position(fn.End()).Line,
	}

	// Determine type: function vs method
	if fn.Recv != nil && fn.Recv.NumFields() > 0 {
		sym.Type = "method"
	} else {
		sym.Type = "function"
	}

	// Build signature
	sym.Signature = buildFuncSignature(fset, fn, src)

	// Extract docstring
	if fn.Doc != nil {
		sym.Docstring = fn.Doc.Text()
	}

	return sym
}

// buildFuncSignature reconstructs the function signature from source.
// It extracts from "func" keyword to the opening brace of the body.
func buildFuncSignature(fset *token.FileSet, fn *ast.FuncDecl, src []byte) string {
	start := fset.Position(fn.Pos()).Offset

	var end int
	if fn.Body != nil {
		// End at the opening brace
		end = fset.Position(fn.Body.Lbrace).Offset
	} else {
		// No body (e.g., external function declaration)
		end = fset.Position(fn.End()).Offset
	}

	if start >= 0 && end > start && end <= len(src) {
		sig := string(src[start:end])
		// Clean up: remove trailing whitespace and newlines
		sig = strings.TrimRight(sig, " \t\n\r{")
		return strings.TrimSpace(sig)
	}

	// Fallback: build signature manually
	return buildFuncSignatureManual(fn)
}

// buildFuncSignatureManual constructs a signature when source slicing fails.
func buildFuncSignatureManual(fn *ast.FuncDecl) string {
	var sb strings.Builder
	sb.WriteString("func ")

	// Receiver
	if fn.Recv != nil && fn.Recv.NumFields() > 0 {
		sb.WriteString("(")
		for i, field := range fn.Recv.List {
			if i > 0 {
				sb.WriteString(", ")
			}
			if len(field.Names) > 0 {
				sb.WriteString(field.Names[0].Name)
				sb.WriteString(" ")
			}
			writeTypeExpr(&sb, field.Type)
		}
		sb.WriteString(") ")
	}

	sb.WriteString(fn.Name.Name)
	sb.WriteString("(")

	// Parameters
	if fn.Type.Params != nil {
		writeFieldList(&sb, fn.Type.Params)
	}
	sb.WriteString(")")

	// Results
	if fn.Type.Results != nil && fn.Type.Results.NumFields() > 0 {
		if fn.Type.Results.NumFields() == 1 && len(fn.Type.Results.List[0].Names) == 0 {
			sb.WriteString(" ")
			writeTypeExpr(&sb, fn.Type.Results.List[0].Type)
		} else {
			sb.WriteString(" (")
			writeFieldList(&sb, fn.Type.Results)
			sb.WriteString(")")
		}
	}

	return sb.String()
}

// extractGenDecl extracts symbols from general declarations (type, var, const).
func extractGenDecl(fset *token.FileSet, gd *ast.GenDecl) []SymbolInfo {
	var symbols []SymbolInfo

	for _, spec := range gd.Specs {
		switch s := spec.(type) {
		case *ast.TypeSpec:
			sym := SymbolInfo{
				Name:      s.Name.Name,
				Type:      "type",
				StartLine: fset.Position(s.Pos()).Line,
				EndLine:   fset.Position(s.End()).Line,
			}

			// Build a type signature
			switch s.Type.(type) {
			case *ast.StructType:
				sym.Signature = "type " + s.Name.Name + " struct"
			case *ast.InterfaceType:
				sym.Signature = "type " + s.Name.Name + " interface"
			default:
				sym.Signature = "type " + s.Name.Name
			}

			// Docstring: prefer spec-level doc, fall back to decl-level
			if s.Doc != nil {
				sym.Docstring = s.Doc.Text()
			} else if gd.Doc != nil && len(gd.Specs) == 1 {
				sym.Docstring = gd.Doc.Text()
			}

			symbols = append(symbols, sym)

		case *ast.ValueSpec:
			symType := "variable"
			if gd.Tok == token.CONST {
				symType = "const"
			}

			for _, name := range s.Names {
				// Skip blank identifiers
				if name.Name == "_" {
					continue
				}

				sym := SymbolInfo{
					Name:      name.Name,
					Type:      symType,
					StartLine: fset.Position(s.Pos()).Line,
					EndLine:   fset.Position(s.End()).Line,
				}

				// Build signature
				prefix := "var "
				if symType == "const" {
					prefix = "const "
				}
				if s.Type != nil {
					var typeBuf strings.Builder
					writeTypeExpr(&typeBuf, s.Type)
					sym.Signature = prefix + name.Name + " " + typeBuf.String()
				} else {
					sym.Signature = prefix + name.Name
				}

				// Docstring
				if s.Doc != nil {
					sym.Docstring = s.Doc.Text()
				} else if gd.Doc != nil && len(gd.Specs) == 1 {
					sym.Docstring = gd.Doc.Text()
				}

				symbols = append(symbols, sym)
			}
		}
	}

	return symbols
}

// ────────────────────────────────────────────────────────────────
// AST type expression helpers
// ────────────────────────────────────────────────────────────────

// writeFieldList writes a comma-separated parameter/result list.
func writeFieldList(sb *strings.Builder, fl *ast.FieldList) {
	for i, field := range fl.List {
		if i > 0 {
			sb.WriteString(", ")
		}
		// Named parameters
		for j, name := range field.Names {
			if j > 0 {
				sb.WriteString(", ")
			}
			sb.WriteString(name.Name)
		}
		if len(field.Names) > 0 {
			sb.WriteString(" ")
		}
		writeTypeExpr(sb, field.Type)
	}
}

// writeTypeExpr writes a type expression to the string builder.
func writeTypeExpr(sb *strings.Builder, expr ast.Expr) {
	switch t := expr.(type) {
	case *ast.Ident:
		sb.WriteString(t.Name)
	case *ast.SelectorExpr:
		writeTypeExpr(sb, t.X)
		sb.WriteString(".")
		sb.WriteString(t.Sel.Name)
	case *ast.StarExpr:
		sb.WriteString("*")
		writeTypeExpr(sb, t.X)
	case *ast.ArrayType:
		sb.WriteString("[")
		if t.Len != nil {
			writeTypeExpr(sb, t.Len)
		}
		sb.WriteString("]")
		writeTypeExpr(sb, t.Elt)
	case *ast.MapType:
		sb.WriteString("map[")
		writeTypeExpr(sb, t.Key)
		sb.WriteString("]")
		writeTypeExpr(sb, t.Value)
	case *ast.InterfaceType:
		sb.WriteString("interface{}")
	case *ast.Ellipsis:
		sb.WriteString("...")
		writeTypeExpr(sb, t.Elt)
	case *ast.FuncType:
		sb.WriteString("func(")
		if t.Params != nil {
			writeFieldList(sb, t.Params)
		}
		sb.WriteString(")")
		if t.Results != nil && t.Results.NumFields() > 0 {
			sb.WriteString(" ")
			if t.Results.NumFields() == 1 && len(t.Results.List[0].Names) == 0 {
				writeTypeExpr(sb, t.Results.List[0].Type)
			} else {
				sb.WriteString("(")
				writeFieldList(sb, t.Results)
				sb.WriteString(")")
			}
		}
	case *ast.ChanType:
		switch t.Dir {
		case ast.SEND:
			sb.WriteString("chan<- ")
		case ast.RECV:
			sb.WriteString("<-chan ")
		default:
			sb.WriteString("chan ")
		}
		writeTypeExpr(sb, t.Value)
	default:
		sb.WriteString("?")
	}
}
