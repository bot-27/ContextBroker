package parser

import (
	"regexp"
	"strings"
)

var (
	jsFuncDeclRegex  = regexp.MustCompile(`(?:export\s+)?(?:async\s+)?function\s+([a-zA-Z_$][a-zA-Z0-9_$]*)\s*\((.*?)\)`)
	jsArrowFuncRegex = regexp.MustCompile(`(?:export\s+)?(?:const|let|var)\s+([a-zA-Z_$][a-zA-Z0-9_$]*)\s*=\s*(?:async\s*)?\((.*?)\)\s*=>`)
	jsClassRegex     = regexp.MustCompile(`(?:export\s+)?class\s+([a-zA-Z_$][a-zA-Z0-9_$]*)`)
	jsMethodRegex    = regexp.MustCompile(`^\s*(?:async\s+)?([a-zA-Z_$][a-zA-Z0-9_$]*)\s*\((.*?)\)\s*\{`)
	jsCallRegex      = regexp.MustCompile(`\b([a-zA-Z_$][a-zA-Z0-9_$]*(?:\.[a-zA-Z_$][a-zA-Z0-9_$]*)*)\s*\(`)
)

// JSParser handles JavaScript and TypeScript files (.js, .jsx, .ts, .tsx).
type JSParser struct{}

// NewJSParser creates a new JS/TS parser.
func NewJSParser() *JSParser {
	return &JSParser{}
}

// SupportedExtensions returns extensions handled by JSParser.
func (p *JSParser) SupportedExtensions() []string {
	return []string{".js", ".jsx", ".ts", ".tsx"}
}

// Parse extracts symbols and call graphs from JS/TS source code.
func (p *JSParser) Parse(filename string, src []byte) (*ParseResult, error) {
	result := &ParseResult{
		FilePath: filename,
	}

	lines := splitLines(src)
	lineCount := len(lines)

	type activeScope struct {
		symbolIndex int
		braceDepth  int
	}
	var currentScope *activeScope
	globalBraceDepth := 0

	for i := 0; i < lineCount; i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)

		// Count brace balance for scope tracking
		openBraces := strings.Count(line, "{")
		closeBraces := strings.Count(line, "}")

		// Extract preceding JSDoc comment if any
		doc := extractJSDoc(lines, i)

		// Check class declaration
		if loc := jsClassRegex.FindStringSubmatch(trimmed); len(loc) > 0 {
			className := loc[1]
			sym := SymbolInfo{
				Name:      className,
				Type:      "type",
				StartLine: i + 1,
				EndLine:   i + 1,
				Signature: trimmed,
				Docstring: doc,
			}
			result.Symbols = append(result.Symbols, sym)
		} else if loc := jsFuncDeclRegex.FindStringSubmatch(trimmed); len(loc) > 0 {
			// Check standard function declaration
			funcName := loc[1]
			sym := SymbolInfo{
				Name:      funcName,
				Type:      "function",
				StartLine: i + 1,
				EndLine:   i + 1,
				Signature: trimmed,
				Docstring: doc,
			}
			idx := len(result.Symbols)
			result.Symbols = append(result.Symbols, sym)
			currentScope = &activeScope{symbolIndex: idx, braceDepth: globalBraceDepth}
		} else if loc := jsArrowFuncRegex.FindStringSubmatch(trimmed); len(loc) > 0 {
			// Check arrow function declaration
			funcName := loc[1]
			sym := SymbolInfo{
				Name:      funcName,
				Type:      "function",
				StartLine: i + 1,
				EndLine:   i + 1,
				Signature: trimmed,
				Docstring: doc,
			}
			idx := len(result.Symbols)
			result.Symbols = append(result.Symbols, sym)
			currentScope = &activeScope{symbolIndex: idx, braceDepth: globalBraceDepth}
		} else if currentScope != nil && currentScope.symbolIndex < len(result.Symbols) {
			// Check method inside class or object
			if loc := jsMethodRegex.FindStringSubmatch(line); len(loc) > 0 {
				mName := loc[1]
				if mName != "if" && mName != "for" && mName != "while" && mName != "switch" && mName != "catch" {
					sym := SymbolInfo{
						Name:      mName,
						Type:      "method",
						StartLine: i + 1,
						EndLine:   i + 1,
						Signature: trimmed,
						Docstring: doc,
					}
					idx := len(result.Symbols)
					result.Symbols = append(result.Symbols, sym)
					currentScope = &activeScope{symbolIndex: idx, braceDepth: globalBraceDepth}
				}
			}
		}

		// Extract calls if inside an active function/method scope
		if currentScope != nil {
			activeSym := &result.Symbols[currentScope.symbolIndex]
			matches := jsCallRegex.FindAllStringSubmatch(line, -1)
			for _, match := range matches {
				callee := match[1]
				if callee == "function" || callee == "if" || callee == "while" || callee == "for" || callee == "switch" || callee == "catch" || callee == "require" || callee == "import" {
					continue
				}
				result.Calls = append(result.Calls, CallInfo{
					CallerName: activeSym.Name,
					CalleeName: callee,
					Line:       i + 1,
				})
			}
		}

		globalBraceDepth += (openBraces - closeBraces)
		if currentScope != nil && globalBraceDepth <= currentScope.braceDepth {
			result.Symbols[currentScope.symbolIndex].EndLine = i + 1
			currentScope = nil
		}
	}

	return result, nil
}

func extractJSDoc(lines []string, targetLineIdx int) string {
	if targetLineIdx == 0 {
		return ""
	}
	prevIdx := targetLineIdx - 1
	trimmed := strings.TrimSpace(lines[prevIdx])
	if !strings.HasSuffix(trimmed, "*/") {
		return ""
	}

	var docLines []string
	for j := prevIdx; j >= 0; j-- {
		l := strings.TrimSpace(lines[j])
		cleaned := strings.TrimPrefix(l, "/**")
		cleaned = strings.TrimPrefix(cleaned, "/*")
		cleaned = strings.TrimSuffix(cleaned, "*/")
		cleaned = strings.TrimPrefix(strings.TrimSpace(cleaned), "*")
		docLines = append([]string{strings.TrimSpace(cleaned)}, docLines...)

		if strings.HasPrefix(l, "/**") || strings.HasPrefix(l, "/*") {
			break
		}
	}
	return strings.TrimSpace(strings.Join(docLines, "\n"))
}
