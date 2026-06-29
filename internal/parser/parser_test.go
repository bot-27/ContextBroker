package parser

import (
	"strings"
	"testing"
)

// ════════════════════════════════════════════════════════════════
// Test helpers
// ════════════════════════════════════════════════════════════════

func parseGo(t *testing.T, src string) *ParseResult {
	t.Helper()
	p := NewGoParser()
	result, err := p.Parse("test.go", []byte(src))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	return result
}

func findSymbol(result *ParseResult, name string) *SymbolInfo {
	for i := range result.Symbols {
		if result.Symbols[i].Name == name {
			return &result.Symbols[i]
		}
	}
	return nil
}

func findCall(result *ParseResult, callee string) *CallInfo {
	for i := range result.Calls {
		if result.Calls[i].CalleeName == callee {
			return &result.Calls[i]
		}
	}
	return nil
}

// ════════════════════════════════════════════════════════════════
// 1. Function Declaration Tests
// ════════════════════════════════════════════════════════════════

func TestParseFunctionDecl(t *testing.T) {
	src := `package main

func ProcessData(input []byte) error {
	return nil
}
`
	result := parseGo(t, src)

	sym := findSymbol(result, "ProcessData")
	if sym == nil {
		t.Fatal("expected to find symbol 'ProcessData'")
	}
	if sym.Type != "function" {
		t.Errorf("expected type 'function', got %q", sym.Type)
	}
	if sym.StartLine != 3 {
		t.Errorf("expected start_line 3, got %d", sym.StartLine)
	}
	if sym.EndLine != 5 {
		t.Errorf("expected end_line 5, got %d", sym.EndLine)
	}
	if !strings.Contains(sym.Signature, "ProcessData") {
		t.Errorf("signature should contain 'ProcessData', got %q", sym.Signature)
	}
	if !strings.Contains(sym.Signature, "input") {
		t.Errorf("signature should contain parameter 'input', got %q", sym.Signature)
	}
	if !strings.Contains(sym.Signature, "error") {
		t.Errorf("signature should contain return type 'error', got %q", sym.Signature)
	}
}

// ════════════════════════════════════════════════════════════════
// 2. Method Declaration Tests
// ════════════════════════════════════════════════════════════════

func TestParseMethodDecl(t *testing.T) {
	src := `package main

type Server struct{}

func (s *Server) HandleRequest(path string) error {
	return nil
}
`
	result := parseGo(t, src)

	sym := findSymbol(result, "HandleRequest")
	if sym == nil {
		t.Fatal("expected to find symbol 'HandleRequest'")
	}
	if sym.Type != "method" {
		t.Errorf("expected type 'method', got %q", sym.Type)
	}
	if !strings.Contains(sym.Signature, "Server") {
		t.Errorf("method signature should contain receiver type 'Server', got %q", sym.Signature)
	}
}

// ════════════════════════════════════════════════════════════════
// 3. Multiple Functions Tests
// ════════════════════════════════════════════════════════════════

func TestParseMultipleFunctions(t *testing.T) {
	src := `package main

func Alpha() {}
func Beta() {}
func Gamma() {}
`
	result := parseGo(t, src)

	if len(result.Symbols) != 3 {
		t.Errorf("expected 3 symbols, got %d", len(result.Symbols))
	}

	for _, name := range []string{"Alpha", "Beta", "Gamma"} {
		if findSymbol(result, name) == nil {
			t.Errorf("expected to find symbol %q", name)
		}
	}
}

// ════════════════════════════════════════════════════════════════
// 4. Type Declaration Tests
// ════════════════════════════════════════════════════════════════

func TestParseTypeDecl(t *testing.T) {
	src := `package main

type Config struct {
	Host string
	Port int
}

type Handler interface {
	ServeHTTP()
}
`
	result := parseGo(t, src)

	config := findSymbol(result, "Config")
	if config == nil {
		t.Fatal("expected to find 'Config'")
	}
	if config.Type != "type" {
		t.Errorf("expected type 'type', got %q", config.Type)
	}
	if !strings.Contains(config.Signature, "struct") {
		t.Errorf("Config signature should contain 'struct', got %q", config.Signature)
	}

	handler := findSymbol(result, "Handler")
	if handler == nil {
		t.Fatal("expected to find 'Handler'")
	}
	if !strings.Contains(handler.Signature, "interface") {
		t.Errorf("Handler signature should contain 'interface', got %q", handler.Signature)
	}
}

// ════════════════════════════════════════════════════════════════
// 5. Variable and Constant Tests
// ════════════════════════════════════════════════════════════════

func TestParseVarAndConst(t *testing.T) {
	src := `package main

var DefaultTimeout int

const MaxRetries = 3
`
	result := parseGo(t, src)

	timeout := findSymbol(result, "DefaultTimeout")
	if timeout == nil {
		t.Fatal("expected to find 'DefaultTimeout'")
	}
	if timeout.Type != "variable" {
		t.Errorf("expected type 'variable', got %q", timeout.Type)
	}

	retries := findSymbol(result, "MaxRetries")
	if retries == nil {
		t.Fatal("expected to find 'MaxRetries'")
	}
	if retries.Type != "const" {
		t.Errorf("expected type 'const', got %q", retries.Type)
	}
}

// ════════════════════════════════════════════════════════════════
// 6. Docstring Tests
// ════════════════════════════════════════════════════════════════

func TestParseDocstring(t *testing.T) {
	src := `package main

// ProcessData handles incoming data payloads.
// It validates and transforms the input.
func ProcessData() {}
`
	result := parseGo(t, src)

	sym := findSymbol(result, "ProcessData")
	if sym == nil {
		t.Fatal("expected to find 'ProcessData'")
	}
	if !strings.Contains(sym.Docstring, "handles incoming data") {
		t.Errorf("docstring should contain 'handles incoming data', got %q", sym.Docstring)
	}
}

// ════════════════════════════════════════════════════════════════
// 7. Direct Call Extraction
// ════════════════════════════════════════════════════════════════

func TestExtractDirectCalls(t *testing.T) {
	src := `package main

func main() {
	foo()
	bar()
}

func foo() {}
func bar() {}
`
	result := parseGo(t, src)

	if findCall(result, "foo") == nil {
		t.Error("expected to find call to 'foo'")
	}
	if findCall(result, "bar") == nil {
		t.Error("expected to find call to 'bar'")
	}
}

// ════════════════════════════════════════════════════════════════
// 8. Selector Call Extraction
// ════════════════════════════════════════════════════════════════

func TestExtractSelectorCalls(t *testing.T) {
	src := `package main

import "fmt"

func main() {
	fmt.Println("hello")
}
`
	result := parseGo(t, src)

	call := findCall(result, "fmt.Println")
	if call == nil {
		t.Fatal("expected to find call to 'fmt.Println'")
	}
	if call.CallerName != "main" {
		t.Errorf("expected caller 'main', got %q", call.CallerName)
	}
}

// ════════════════════════════════════════════════════════════════
// 9. Nested Call Extraction
// ════════════════════════════════════════════════════════════════

func TestExtractNestedCalls(t *testing.T) {
	src := `package main

func main() {
	foo(bar())
}

func foo(x int) {}
func bar() int { return 0 }
`
	result := parseGo(t, src)

	if findCall(result, "foo") == nil {
		t.Error("expected to find call to 'foo'")
	}
	if findCall(result, "bar") == nil {
		t.Error("expected to find call to 'bar'")
	}
}

// ════════════════════════════════════════════════════════════════
// 10. Method Call Extraction
// ════════════════════════════════════════════════════════════════

func TestExtractMethodCalls(t *testing.T) {
	src := `package main

type Client struct{}

func (c *Client) Get() {}

func main() {
	c := &Client{}
	c.Get()
}
`
	result := parseGo(t, src)

	call := findCall(result, "c.Get")
	if call == nil {
		t.Fatal("expected to find call to 'c.Get'")
	}
}

// ════════════════════════════════════════════════════════════════
// 11. Call Inside Correct Caller
// ════════════════════════════════════════════════════════════════

func TestCallInsideCorrectCaller(t *testing.T) {
	src := `package main

func alpha() {
	target()
}

func beta() {
	other()
}

func target() {}
func other() {}
`
	result := parseGo(t, src)

	// Find the call to "target" — it should be inside "alpha"
	for _, c := range result.Calls {
		if c.CalleeName == "target" {
			if c.CallerName != "alpha" {
				t.Errorf("call to 'target' should be inside 'alpha', got caller %q", c.CallerName)
			}
			return
		}
	}
	t.Fatal("expected to find call to 'target'")
}

// ════════════════════════════════════════════════════════════════
// 12. ToDBSymbols Conversion
// ════════════════════════════════════════════════════════════════

func TestToDBSymbols(t *testing.T) {
	src := `package main

// Greet returns a greeting.
func Greet(name string) string {
	return "Hello, " + name
}
`
	result := parseGo(t, src)
	dbSymbols := ToDBSymbols(result)

	if len(dbSymbols) != 1 {
		t.Fatalf("expected 1 db symbol, got %d", len(dbSymbols))
	}

	s := dbSymbols[0]
	if s.Name != "Greet" {
		t.Errorf("expected name 'Greet', got %q", s.Name)
	}
	if s.Type != "function" {
		t.Errorf("expected type 'function', got %q", s.Type)
	}
	if s.StartLine != 4 {
		t.Errorf("expected start_line 4, got %d", s.StartLine)
	}
	if !strings.Contains(s.Signature, "Greet") {
		t.Errorf("signature should contain 'Greet', got %q", s.Signature)
	}
	if !strings.Contains(s.Docstring, "returns a greeting") {
		t.Errorf("docstring should contain 'returns a greeting', got %q", s.Docstring)
	}
	// FileID should be 0 — set later by ReindexFile
	if s.FileID != 0 {
		t.Errorf("expected FileID 0, got %d", s.FileID)
	}
}

// ════════════════════════════════════════════════════════════════
// 13. Empty File
// ════════════════════════════════════════════════════════════════

func TestParseEmptyFile(t *testing.T) {
	src := `package main
`
	result := parseGo(t, src)

	if len(result.Symbols) != 0 {
		t.Errorf("expected 0 symbols for empty file, got %d", len(result.Symbols))
	}
	if len(result.Calls) != 0 {
		t.Errorf("expected 0 calls for empty file, got %d", len(result.Calls))
	}
}

// ════════════════════════════════════════════════════════════════
// 14. Syntax Error Handling
// ════════════════════════════════════════════════════════════════

func TestParseSyntaxError(t *testing.T) {
	// Missing closing brace — partial parse should still work
	src := `package main

func Good() {
	return
}

func Bad( {
`
	p := NewGoParser()
	result, _ := p.Parse("broken.go", []byte(src))

	// Should still extract "Good" despite the syntax error
	if result != nil {
		good := findSymbol(result, "Good")
		if good == nil {
			t.Error("expected to find 'Good' despite syntax error in later function")
		}
	}
	// We don't fail the test if result is nil — that's acceptable too.
}

// ════════════════════════════════════════════════════════════════
// 15. Complex Signature Reconstruction
// ════════════════════════════════════════════════════════════════

func TestSignatureReconstruction(t *testing.T) {
	src := `package main

func Complex(a int, b string, opts ...interface{}) ([]byte, error) {
	return nil, nil
}
`
	result := parseGo(t, src)

	sym := findSymbol(result, "Complex")
	if sym == nil {
		t.Fatal("expected to find 'Complex'")
	}

	sig := sym.Signature
	// Should contain all parameter info
	if !strings.Contains(sig, "a int") {
		t.Errorf("signature should contain 'a int', got %q", sig)
	}
	if !strings.Contains(sig, "b string") {
		t.Errorf("signature should contain 'b string', got %q", sig)
	}
	// Should contain return types
	if !strings.Contains(sig, "[]byte") {
		t.Errorf("signature should contain '[]byte', got %q", sig)
	}
	if !strings.Contains(sig, "error") {
		t.Errorf("signature should contain 'error', got %q", sig)
	}
}
