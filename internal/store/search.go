package store

import (
	"strings"
	"unicode"
)

// ftsQuery turns what the user typed into an FTS5 expression. Every run of
// letters, digits and marks is a prefix term, joined with AND, so "spider
// man" finds the same release as "spider-man" while the user is still
// typing, and punctuation from a release name can never be read as FTS
// syntax.
func ftsQuery(query string) string {
	var terms []string
	seen := map[string]bool{}
	for _, field := range strings.Fields(strings.ToLower(query)) {
		var word strings.Builder
		flush := func() {
			term := word.String()
			word.Reset()
			if term == "" || seen[term] {
				return
			}
			seen[term] = true
			terms = append(terms, `"`+strings.ReplaceAll(term, `"`, `""`)+`"*`)
		}
		for _, r := range field {
			if unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) {
				word.WriteRune(r)
			} else {
				flush()
			}
		}
		flush()
	}
	return strings.Join(terms, " AND ")
}
