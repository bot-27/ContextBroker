package parser

import (
	"strings"
	"testing"
)

func TestMultiParserRouting(t *testing.T) {
	mp := NewMultiParser(NewGoParser(), NewPythonParser(), NewJSParser())

	exts := mp.SupportedExtensions()
	if len(exts) < 6 {
		t.Fatalf("expected at least 6 supported extensions, got %d", len(exts))
	}

	if !mp.SupportsExtension(".go") || !mp.SupportsExtension(".py") || !mp.SupportsExtension(".ts") {
		t.Errorf("expected support for .go, .py, and .ts")
	}

	pySrc := `
def calculate_total(price, tax):
    """Calculates total price after tax."""
    return price + tax
`
	result, err := mp.Parse("billing.py", []byte(pySrc))
	if err != nil {
		t.Fatalf("Failed to parse Python file: %v", err)
	}

	if len(result.Symbols) != 1 {
		t.Fatalf("expected 1 symbol, got %d", len(result.Symbols))
	}
	sym := result.Symbols[0]
	if sym.Name != "calculate_total" {
		t.Errorf("expected symbol name 'calculate_total', got %q", sym.Name)
	}
	if !strings.Contains(sym.Docstring, "Calculates total price") {
		t.Errorf("expected docstring content, got %q", sym.Docstring)
	}
}

func TestPythonParserSymbolsAndCalls(t *testing.T) {
	pySrc := `
class DataProcessor:
    """Processor class docstring."""
    def process(self, data):
        validate(data)
        self.save(data)

def validate(d):
    pass
`
	p := NewPythonParser()
	result, err := p.Parse("processor.py", []byte(pySrc))
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	if len(result.Symbols) < 3 {
		t.Fatalf("expected at least 3 symbols (DataProcessor, process, validate), got %d", len(result.Symbols))
	}

	classSym := result.Symbols[0]
	if classSym.Name != "DataProcessor" || classSym.Type != "type" {
		t.Errorf("expected class DataProcessor of type 'type', got %s (%s)", classSym.Name, classSym.Type)
	}

	methodSym := result.Symbols[1]
	if methodSym.Name != "process" || methodSym.Type != "method" {
		t.Errorf("expected method process of type 'method', got %s (%s)", methodSym.Name, methodSym.Type)
	}

	// Verify calls inside process
	foundValidate := false
	for _, call := range result.Calls {
		if call.CallerName == "process" && call.CalleeName == "validate" {
			foundValidate = true
		}
	}
	if !foundValidate {
		t.Errorf("expected call from process to validate")
	}
}

func TestJSParserSymbolsAndCalls(t *testing.T) {
	jsSrc := `
/**
 * Serves HTTP requests.
 */
function serveRequests(req, res) {
    logInfo(req);
    res.send("OK");
}

const handleAuth = async (token) => {
    verifyToken(token);
};
`
	p := NewJSParser()
	result, err := p.Parse("server.js", []byte(jsSrc))
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	if len(result.Symbols) != 2 {
		t.Fatalf("expected 2 symbols, got %d", len(result.Symbols))
	}

	sym1 := result.Symbols[0]
	if sym1.Name != "serveRequests" {
		t.Errorf("expected serveRequests, got %q", sym1.Name)
	}
	if !strings.Contains(sym1.Docstring, "Serves HTTP requests") {
		t.Errorf("expected docstring, got %q", sym1.Docstring)
	}

	sym2 := result.Symbols[1]
	if sym2.Name != "handleAuth" {
		t.Errorf("expected handleAuth, got %q", sym2.Name)
	}
}
