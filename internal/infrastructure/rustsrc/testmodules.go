// Package rustsrc finds the parts of a Rust source file that coverage of the
// product code should not count.
package rustsrc

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.klarlabs.de/coverctl/internal/pathutil"
)

// maxSourceBytes caps a source file named by a coverage report.
const maxSourceBytes = 16 << 20 // 16 MiB

// Range is a run of lines, both ends included, counted from 1.
type Range struct{ First, Last int }

// Contains reports whether line lies in one of the ranges.
func Contains(ranges []Range, line int) bool {
	for _, r := range ranges {
		if line >= r.First && line <= r.Last {
			return true
		}
	}
	return false
}

var (
	// test, alone or in all(), compiles for tests only; any() and not() do not.
	testAttribute = regexp.MustCompile(`^([ \t]*)#\[cfg\((?:test|all\(test\b.*\))\)\][ \t]*$`)
	moduleHeader  = regexp.MustCompile(`^[ \t]*(?:pub(?:\([^)]*\))?[ \t]+)?mod[ \t]+(?:r#)?[\p{L}\p{N}_]+[ \t]*\{(.*)$`)
)

// TestModules returns the inline test modules of a source: each
// `#[cfg(test)] mod name {` (or `#[cfg(all(test, …))]`) with its attribute, up to the closing brace at the
// attribute's indentation, as rustfmt writes it. Comments and the contents of
// literals are not read as code. A module without such an end is an error that
// names the file and the line.
func TestModules(name string, src []byte) ([]Range, error) {
	lines := strings.Split(string(code(src)), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " \t\r")
	}
	var ranges []Range
	for i := 0; i < len(lines); i++ {
		attribute := testAttribute.FindStringSubmatch(lines[i])
		if attribute == nil {
			continue
		}
		header := itemAfter(lines, i+1)
		if header == len(lines) {
			continue
		}
		module := moduleHeader.FindStringSubmatch(lines[header])
		if module == nil {
			continue
		}
		last := header
		if !strings.HasSuffix(module[1], "}") {
			last = lineFrom(lines, header+1, attribute[1]+"}")
			if last == len(lines) {
				return nil, fmt.Errorf("%s:%d: no closing brace at the indentation of this #[cfg(test)] module; format the file with rustfmt", name, i+1)
			}
		}
		ranges = append(ranges, Range{First: i + 1, Last: last + 1})
		i = last
	}
	return ranges, nil
}

// itemAfter returns the index of the first line from i that is neither blank nor
// part of an attribute, or len(lines).
func itemAfter(lines []string, i int) int {
	open := 0
	for ; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if open == 0 && line != "" && !strings.HasPrefix(line, "#[") {
			return i
		}
		open += strings.Count(line, "[") - strings.Count(line, "]")
	}
	return i
}

func lineFrom(lines []string, i int, want string) int {
	for ; i < len(lines); i++ {
		if lines[i] == want {
			return i
		}
	}
	return i
}

// code returns src with comments and the contents of string and character
// literals blanked. Line breaks stay, so line numbers do not move.
func code(src []byte) []byte {
	out := bytes.Clone(src)
	for i := 0; i < len(src); {
		from, to, next := literalOrComment(src, i)
		for j := from; j < to; j++ {
			if out[j] != '\n' {
				out[j] = ' '
			}
		}
		i = next
	}
	return out
}

// literalOrComment reads what starts at i: the bytes to blank, from..to, and
// where to read on.
func literalOrComment(src []byte, i int) (from, to, next int) {
	rest := src[i:]
	switch {
	case bytes.HasPrefix(rest, []byte("//")):
		end := i + indexOrLen(rest, []byte("\n"))
		return i, end, end
	case bytes.HasPrefix(rest, []byte("/*")):
		end := commentEnd(src, i)
		return i, end, end
	case src[i] == '"':
		end := stringEnd(src, i+1, '"')
		return i + 1, end, end + 1
	case src[i] == '\'':
		return charLiteral(src, i)
	}
	// An identifier is read as a whole, so that only the prefixes r, br and cr
	// start a raw string.
	word := i
	for word < len(src) {
		r, size := utf8.DecodeRune(src[word:])
		if r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			break
		}
		word += size
	}
	switch string(src[i:word]) {
	case "":
		return i, i, i + 1
	case "r", "br", "cr":
		hashes := word
		for hashes < len(src) && src[hashes] == '#' {
			hashes++
		}
		if hashes < len(src) && src[hashes] == '"' {
			closing := append([]byte{'"'}, src[word:hashes]...)
			end := hashes + 1 + indexOrLen(src[hashes+1:], closing)
			return hashes + 1, end, end + len(closing)
		}
	}
	return i, i, word
}

// charLiteral reads a character literal or the quote that starts a lifetime.
func charLiteral(src []byte, i int) (from, to, next int) {
	if i+2 < len(src) && src[i+1] == '\\' {
		end := stringEnd(src, i+1, '\'')
		return i + 1, end, end + 1
	}
	if i+1 < len(src) {
		_, size := utf8.DecodeRune(src[i+1:])
		if end := i + 1 + size; end < len(src) && src[end] == '\'' {
			return i + 1, end, end + 1
		}
	}
	return i, i, i + 1
}

// stringEnd returns the index of the closing quote, or len(src).
func stringEnd(src []byte, i int, quote byte) int {
	for ; i < len(src); i++ {
		switch src[i] {
		case '\\':
			i++
		case quote:
			return i
		}
	}
	return len(src)
}

// commentEnd returns the index after the block comment at i; Rust nests them.
func commentEnd(src []byte, i int) int {
	depth := 0
	for i+1 < len(src) {
		switch {
		case src[i] == '/' && src[i+1] == '*':
			depth++
			i += 2
		case src[i] == '*' && src[i+1] == '/':
			depth--
			i += 2
			if depth == 0 {
				return i
			}
		default:
			i++
		}
	}
	return len(src)
}

func indexOrLen(s, sep []byte) int {
	if i := bytes.Index(s, sep); i >= 0 {
		return i
	}
	return len(s)
}

// Reader reads the test modules of the source files under one root.
type Reader struct{ Root string }

// TestModules returns the inline test modules of the file a coverage report
// names, absolute or relative to the root. A file outside the root is not part
// of the project and has none. A file that should be there and cannot be read
// is an error: its test lines could not be told from the others.
func (r Reader) TestModules(file string) ([]Range, error) {
	path, err := pathutil.ValidateScopedPath(file, r.Root)
	if errors.Is(err, pathutil.ErrPathEscapesBase) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("source %q of the coverage report: %w", file, err)
	}
	src, err := readRegular(path)
	if err != nil {
		return nil, fmt.Errorf("source %s of the coverage report cannot be read, so its test modules cannot be left out; run the report against the sources it was made from: %w", file, err)
	}
	return TestModules(file, src)
}

// readRegular reads a regular file of a bounded size. A named pipe would block.
func readRegular(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxSourceBytes {
		return nil, fmt.Errorf("%s: not a regular file of at most %d bytes", path, maxSourceBytes)
	}
	f, err := os.Open(path) // #nosec G304 - scoped to the project root by the caller
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(io.LimitReader(f, maxSourceBytes))
}
