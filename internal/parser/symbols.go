package parser

import (
	db "github.com/contextbroker/context-broker/internal/db"
)

// ToDBSymbols converts parser SymbolInfo output into db.Symbol structs
// ready for Indexer.ReindexFile. The FileID field is left as 0 — it
// will be set by ReindexFile when the file record is upserted.
func ToDBSymbols(result *ParseResult) []db.Symbol {
	if result == nil {
		return nil
	}

	symbols := make([]db.Symbol, 0, len(result.Symbols))
	for _, s := range result.Symbols {
		symbols = append(symbols, db.Symbol{
			Name:      s.Name,
			Type:      s.Type,
			StartLine: s.StartLine,
			EndLine:   s.EndLine,
			Signature: s.Signature,
			Docstring: s.Docstring,
		})
	}
	return symbols
}

// ParseAndIndex is the complete pipeline:
//  1. Parse the file using the given Parser
//  2. Convert symbols to db.Symbol structs
//  3. Return both symbols and raw call info
//
// The caller is responsible for calling Indexer.ReindexFile with the
// returned symbols and then resolving CallInfo entries to edge records.
func ParseAndIndex(p Parser, filepath string, src []byte) ([]db.Symbol, []CallInfo, error) {
	result, err := p.Parse(filepath, src)
	if err != nil {
		return nil, nil, err
	}

	symbols := ToDBSymbols(result)
	return symbols, result.Calls, nil
}
