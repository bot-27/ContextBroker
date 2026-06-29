package parser

// ParseResult holds everything extracted from a single file's AST.
type ParseResult struct {
	FilePath string
	Symbols  []SymbolInfo
	Calls    []CallInfo
}

// SymbolInfo represents a definition extracted from source code.
type SymbolInfo struct {
	Name      string // e.g. "ProcessData", "MyStruct"
	Type      string // "function", "method", "type", "variable", "const"
	StartLine int
	EndLine   int
	Signature string // e.g. "func ProcessData(input []byte) error"
	Docstring string // leading comment block
}

// CallInfo represents a call expression found within a symbol's body.
type CallInfo struct {
	CallerName string // the enclosing function/method name
	CalleeName string // what's being called, e.g. "fmt.Println" or "foo"
	Line       int    // line number of the call
}

// Parser is the interface for language-specific source code parsers.
type Parser interface {
	// Parse takes file contents and returns extracted symbols and calls.
	Parse(filename string, src []byte) (*ParseResult, error)

	// SupportedExtensions returns file extensions this parser handles (e.g. ".go").
	SupportedExtensions() []string
}
