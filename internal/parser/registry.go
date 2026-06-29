package parser

import (
	"fmt"
	"path/filepath"
	"strings"
)

// MultiParser aggregates multiple language parsers and delegates parsing based on file extension.
type MultiParser struct {
	parsers []Parser
	extMap  map[string]Parser
}

// NewMultiParser creates a registry initialized with the given parsers.
func NewMultiParser(parsers ...Parser) *MultiParser {
	mp := &MultiParser{
		parsers: parsers,
		extMap:  make(map[string]Parser),
	}
	for _, p := range parsers {
		for _, ext := range p.SupportedExtensions() {
			mp.extMap[strings.ToLower(ext)] = p
		}
	}
	return mp
}

// SupportedExtensions returns all file extensions handled by registered parsers.
func (mp *MultiParser) SupportedExtensions() []string {
	exts := make([]string, 0, len(mp.extMap))
	for ext := range mp.extMap {
		exts = append(exts, ext)
	}
	return exts
}

// SupportsExtension checks whether a given file extension is supported.
func (mp *MultiParser) SupportsExtension(ext string) bool {
	_, ok := mp.extMap[strings.ToLower(ext)]
	return ok
}

// Parse delegates parsing to the matching language parser for the given file's extension.
func (mp *MultiParser) Parse(filename string, src []byte) (*ParseResult, error) {
	ext := strings.ToLower(filepath.Ext(filename))
	p, ok := mp.extMap[ext]
	if !ok {
		return nil, fmt.Errorf("no parser registered for extension %q", ext)
	}
	return p.Parse(filename, src)
}
