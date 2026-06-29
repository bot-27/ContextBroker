package parser

import (
	"bufio"
	"bytes"
	"regexp"
	"strings"
)

var (
	pyClassRegex = regexp.MustCompile(`^\s*class\s+([a-zA-Z_][a-zA-Z0-9_]*)\s*(?:\((.*?)\))?:`)
	pyFuncRegex  = regexp.MustCompile(`^\s*def\s+([a-zA-Z_][a-zA-Z0-9_]*)\s*\((.*?)\)\s*(?:->\s*([^:]+))?:`)
	pyCallRegex  = regexp.MustCompile(`\b([a-zA-Z_][a-zA-Z0-9_]*(?:\.[a-zA-Z_][a-zA-Z0-9_]*)*)\s*\(`)
)

// PythonParser parses Python (.py) source files for definitions and calls.
type PythonParser struct{}

// NewPythonParser creates a new Python parser.
func NewPythonParser() *PythonParser {
	return &PythonParser{}
}

// SupportedExtensions returns [".py"].
func (p *PythonParser) SupportedExtensions() []string {
	return []string{".py"}
}

// Parse extracts symbols and call graphs from Python source code.
func (p *PythonParser) Parse(filename string, src []byte) (*ParseResult, error) {
	result := &ParseResult{
		FilePath: filename,
	}

	lines := splitLines(src)
	lineCount := len(lines)

	type openScope struct {
		symbolIndex int
		indent      int
	}
	var scopeStack []openScope

	for i := 0; i < lineCount; i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)

		// Skip comments and blank lines for structure checks
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}

		currentIndent := getIndent(line)

		// Close scope if current indent is <= scope indent
		for len(scopeStack) > 0 && currentIndent <= scopeStack[len(scopeStack)-1].indent {
			top := scopeStack[len(scopeStack)-1]
			// Set end line to previous line
			endL := i
			if endL < result.Symbols[top.symbolIndex].StartLine {
				endL = result.Symbols[top.symbolIndex].StartLine
			}
			result.Symbols[top.symbolIndex].EndLine = endL
			scopeStack = scopeStack[:len(scopeStack)-1]
		}

		// Check class declaration
		if loc := pyClassRegex.FindStringSubmatch(line); len(loc) > 0 {
			className := loc[1]
			sig := strings.TrimSpace(trimmed)
			sig = strings.TrimSuffix(sig, ":")

			doc := extractPyDocstring(lines, i+1)

			sym := SymbolInfo{
				Name:      className,
				Type:      "type",
				StartLine: i + 1,
				EndLine:   i + 1, // Will be updated when scope ends or EOF
				Signature: sig,
				Docstring: doc,
			}
			idx := len(result.Symbols)
			result.Symbols = append(result.Symbols, sym)
			scopeStack = append(scopeStack, openScope{symbolIndex: idx, indent: currentIndent})
			continue
		}

		// Check function declaration
		if loc := pyFuncRegex.FindStringSubmatch(line); len(loc) > 0 {
			funcName := loc[1]
			symType := "function"
			if len(scopeStack) > 0 {
				parentSym := result.Symbols[scopeStack[len(scopeStack)-1].symbolIndex]
				if parentSym.Type == "type" {
					symType = "method"
				}
			}

			sig := strings.TrimSpace(trimmed)
			sig = strings.TrimSuffix(sig, ":")
			doc := extractPyDocstring(lines, i+1)

			sym := SymbolInfo{
				Name:      funcName,
				Type:      symType,
				StartLine: i + 1,
				EndLine:   i + 1,
				Signature: sig,
				Docstring: doc,
			}
			idx := len(result.Symbols)
			result.Symbols = append(result.Symbols, sym)
			scopeStack = append(scopeStack, openScope{symbolIndex: idx, indent: currentIndent})
			continue
		}

		// Extract calls within active function scope
		if len(scopeStack) > 0 {
			activeSym := &result.Symbols[scopeStack[len(scopeStack)-1].symbolIndex]
			if activeSym.Type == "function" || activeSym.Type == "method" {
				matches := pyCallRegex.FindAllStringSubmatch(line, -1)
				for _, match := range matches {
					callee := match[1]
					// Filter Python keywords
					if callee == "def" || callee == "class" || callee == "if" || callee == "while" || callee == "for" || callee == "return" || callee == "print" {
						continue
					}
					result.Calls = append(result.Calls, CallInfo{
						CallerName: activeSym.Name,
						CalleeName: callee,
						Line:       i + 1,
					})
				}
			}
		}
	}

	// Close remaining open scopes at EOF
	for len(scopeStack) > 0 {
		top := scopeStack[len(scopeStack)-1]
		result.Symbols[top.symbolIndex].EndLine = lineCount
		scopeStack = scopeStack[:len(scopeStack)-1]
	}

	return result, nil
}

func getIndent(line string) int {
	indent := 0
	for _, ch := range line {
		if ch == ' ' {
			indent++
		} else if ch == '\t' {
			indent += 4
		} else {
			break
		}
	}
	return indent
}

func splitLines(src []byte) []string {
	var lines []string
	scanner := bufio.NewScanner(bytes.NewReader(src))
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	return lines
}

func extractPyDocstring(lines []string, nextLineIdx int) string {
	if nextLineIdx >= len(lines) {
		return ""
	}
	line := strings.TrimSpace(lines[nextLineIdx])
	if strings.HasPrefix(line, `"""`) || strings.HasPrefix(line, `'''`) {
		quote := line[:3]
		content := strings.TrimPrefix(line, quote)
		if strings.HasSuffix(content, quote) && len(content) >= 3 {
			return strings.TrimSpace(strings.TrimSuffix(content, quote))
		}
		var docLines []string
		docLines = append(docLines, strings.TrimSpace(content))
		for j := nextLineIdx + 1; j < len(lines); j++ {
			sub := lines[j]
			if strings.Contains(sub, quote) {
				parts := strings.SplitN(sub, quote, 2)
				docLines = append(docLines, strings.TrimSpace(parts[0]))
				break
			}
			docLines = append(docLines, strings.TrimSpace(sub))
		}
		return strings.TrimSpace(strings.Join(docLines, "\n"))
	}
	return ""
}
