package main

import "strings"

// generatedOnPrefix is the start of the line in which the native netlister
// writes the time it ran, the one header line that changes when an unchanged
// design is exported again.
func generatedOnPrefix(dialect string) (comment, prefix string) {
	if dialect == "cdl" {
		return "*", "* Netlisted on:"
	}
	return "//", "// Generated on:"
}

// withoutGeneratedOn drops that line from the comment lines that open a
// native netlist, and nothing else: a netlist without it is returned unchanged.
// It is applied to the native netlist before conversion, whose header the
// exporter then extends with RNL records and, in a library, includes.
func withoutGeneratedOn(text, dialect string) string {
	comment, prefix := generatedOnPrefix(dialect)
	start := 0
	for start < len(text) {
		end := strings.IndexByte(text[start:], '\n')
		if end < 0 {
			end = len(text)
		} else {
			end += start + 1
		}
		line := text[start:end]
		if !strings.HasPrefix(line, comment) {
			break
		}
		if strings.HasPrefix(line, prefix) {
			return text[:start] + text[end:]
		}
		start = end
	}
	return text
}
