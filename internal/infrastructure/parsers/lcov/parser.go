// Package lcov implements a parser for LCOV coverage format.
//
// LCOV format is widely used by:
//   - pytest-cov (Python)
//   - nyc/c8/Jest (JavaScript/TypeScript)
//   - Ruby coverage tools
//   - PHP coverage tools
//   - GCC/LLVM gcov
package lcov

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"go.klarlabs.de/coverctl/internal/application"
	"go.klarlabs.de/coverctl/internal/domain"
	"go.klarlabs.de/coverctl/internal/infrastructure/rustsrc"
	"go.klarlabs.de/coverctl/internal/pathutil"
)

const (
	// maxCoverageBytes caps the total bytes read from a coverage file,
	// bounding memory use against a crafted or corrupt input.
	maxCoverageBytes = 256 << 20 // 256 MiB
	// maxScanLineBytes caps a single scanned line so one unterminated line
	// cannot allocate unbounded memory. Real LCOV lines are tiny.
	maxScanLineBytes = 1 << 20 // 1 MiB
)

// Parser implements ProfileParser for LCOV format.
type Parser struct {
	// testModules, when set, gives the lines of a Rust file that are not
	// counted.
	testModules func(file string) ([]rustsrc.Range, error)
}

// New creates a new LCOV parser.
func New() *Parser {
	return &Parser{}
}

// ExcludingTestModules returns a parser that does not count the inline test
// modules of the Rust files a report names, read from under root.
func (p *Parser) ExcludingTestModules(root string) *Parser {
	return &Parser{testModules: rustsrc.Reader{Root: root}.TestModules}
}

// Format returns the format this parser handles.
func (p *Parser) Format() application.Format {
	return application.FormatLCOV
}

// Parse reads an LCOV coverage file and returns file-level stats.
func (p *Parser) Parse(path string) (map[string]domain.CoverageStat, error) {
	cleanPath, err := pathutil.ValidatePath(path)
	if err != nil {
		return nil, fmt.Errorf("invalid path: %w", err)
	}

	file, err := os.Open(cleanPath) // #nosec G304 - path is validated above
	if err != nil {
		return nil, fmt.Errorf("open lcov file: %w", err)
	}
	defer func() { _ = file.Close() }()

	stats := make(map[string]domain.CoverageStat)
	scanner := bufio.NewScanner(io.LimitReader(file, maxCoverageBytes))
	scanner.Buffer(make([]byte, 0, 64*1024), maxScanLineBytes)

	var currentFile string
	var lines, summary domain.CoverageStat
	var hasLF, hasLH bool
	// The test modules of the current file. A file that has any is counted
	// from its DA lines alone: the LF and LH totals include the tests.
	var tests []rustsrc.Range

	// LCOV producers can count lines differently in DA and LF/LH. Pick
	// a complete pair from one source, including when a count is zero.
	saveRecord := func() {
		if currentFile == "" {
			return
		}
		if hasLF && hasLH && len(tests) == 0 && (summary.Covered <= summary.Total || lines.Total == 0) {
			// More lines hit than found is no usable pair, and never above 100%.
			summary.Covered = min(summary.Covered, summary.Total)
			stats[currentFile] = summary
		} else {
			stats[currentFile] = lines
		}
		currentFile = ""
	}

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		switch {
		case strings.HasPrefix(line, "TN:"):
			// Test name - ignore

		case strings.HasPrefix(line, "SF:"):
			// Source file - start of a new file record
			currentFile = strings.TrimPrefix(line, "SF:")
			lines = domain.CoverageStat{}
			hasLF, hasLH = false, false
			tests = nil
			if p.testModules != nil && strings.HasSuffix(currentFile, ".rs") {
				if tests, err = p.testModules(currentFile); err != nil {
					return nil, err
				}
			}

		case strings.HasPrefix(line, "DA:"):
			// Data line: DA:line_number,execution_count[,checksum]
			parts := strings.Split(strings.TrimPrefix(line, "DA:"), ",")
			if len(parts) >= 2 {
				if number, _ := strconv.Atoi(parts[0]); rustsrc.Contains(tests, number) {
					continue
				}
				lines.Total++
				count, _ := strconv.Atoi(parts[1])
				if count > 0 {
					lines.Covered++
				}
			}

		case strings.HasPrefix(line, "LF:"):
			summary.Total, hasLF = lineCount(strings.TrimPrefix(line, "LF:"))

		case strings.HasPrefix(line, "LH:"):
			summary.Covered, hasLH = lineCount(strings.TrimPrefix(line, "LH:"))

		case line == "end_of_record":
			saveRecord()

			// Branch coverage lines (BRDA, BRF, BRH) - ignored for now
			// Function coverage lines (FN, FNDA, FNF, FNH) - ignored for now
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan lcov file: %w", err)
	}

	saveRecord() // The final record may omit end_of_record.
	return stats, nil
}

func lineCount(s string) (int, bool) {
	n, err := strconv.Atoi(s)
	return n, err == nil && n >= 0
}

// ParseAll merges multiple LCOV profiles into unified stats.
func (p *Parser) ParseAll(paths []string) (map[string]domain.CoverageStat, error) {
	merged := make(map[string]domain.CoverageStat)

	for _, path := range paths {
		stats, err := p.Parse(path)
		if err != nil {
			return nil, err
		}
		for file, stat := range stats {
			existing := merged[file]
			// Take the maximum coverage (profiles may overlap)
			if stat.Total > existing.Total {
				existing.Total = stat.Total
			}
			if stat.Covered > existing.Covered {
				existing.Covered = stat.Covered
			}
			merged[file] = existing
		}
	}

	return merged, nil
}
