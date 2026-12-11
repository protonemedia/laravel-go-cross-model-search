package crossmodelsearch

import "strings"

// ParseTerms splits terms into the words to search for, as a search does
// unless [Search.DontParseTerm] turns it off.
//
// Spaces separate the terms, and double quotes keep a phrase together, so
// `"macos big sur" apple` is two terms: "macos big sur" and "apple". Inside
// quotes, two double quotes stand for one. Empty terms are left out.
func ParseTerms(terms string) []string {
	parsed := []string{}
	var term strings.Builder
	quoted := false
	// A quote opens a phrase only at the start of a term, as in a CSV field.
	atStart := true

	runes := []rune(terms)
	for i := 0; i < len(runes); i++ {
		switch c := runes[i]; {
		case c == '\\' && quoted && i+1 < len(runes):
			// As in PHP's str_getcsv, a backslash inside a phrase keeps the character after it,
			// so \" doesn't close the phrase.
			term.WriteRune(c)
			term.WriteRune(runes[i+1])
			i++
		case c == '"' && quoted && i+1 < len(runes) && runes[i+1] == '"':
			term.WriteRune('"')
			i++
		case c == '"' && quoted:
			quoted = false
		case c == '"' && atStart:
			quoted = true
			atStart = false
		case atStart && term.Len() == 0 && isBlank(c) && opensPhrase(runes[i:]):
			// As in a CSV field, whitespace before the quote that opens a phrase is left out.
		case c == ' ' && !quoted:
			if term.Len() > 0 {
				parsed = append(parsed, term.String())
				term.Reset()
			}
			atStart = true
		default:
			term.WriteRune(c)
			atStart = false
		}
	}
	if term.Len() > 0 {
		parsed = append(parsed, term.String())
	}

	return parsed
}

// isBlank reports whether c is whitespace other than the space that separates terms.
func isBlank(c rune) bool {
	return c == '\t' || c == '\n' || c == '\v' || c == '\f' || c == '\r'
}

// opensPhrase reports whether runes start with whitespace followed by a double quote.
func opensPhrase(runes []rune) bool {
	for _, c := range runes {
		if c == '"' {
			return true
		}
		if !isBlank(c) {
			return false
		}
	}

	return false
}

// fullTextTerms splits a full-text search into the words that SQLite, which
// has no full-text search, matches with like instead: a word with a - in front
// must not appear, and any other word must.
func fullTextTerms(terms string) (required, excluded []string) {
	for term := range strings.SplitSeq(strings.TrimSpace(terms), " ") {
		term = strings.TrimSpace(term)
		switch {
		case term == "":
		case strings.HasPrefix(term, "-"):
			if term = strings.TrimLeft(term, "-"); term != "" {
				excluded = append(excluded, term)
			}
		default:
			if term = strings.TrimLeft(term, "+"); term != "" {
				required = append(required, term)
			}
		}
	}

	return required, excluded
}
