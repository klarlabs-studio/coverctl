package application

import (
	"errors"
	"fmt"
	"strings"

	"go.klarlabs.de/coverctl/internal/domain"
)

// InlineTestExcluder is a ProfileParser that can leave Rust's inline test
// modules out of a report.
type InlineTestExcluder interface {
	// ExcludingInlineTests returns a parser that reads the sources under root
	// and does not count the lines of their test modules.
	ExcludingInlineTests(root string) ProfileParser
}

// errNoBaseSource is why compare refuses with rust.exclude_inline_tests set.
var errNoBaseSource = errors.New("rust.exclude_inline_tests is set, and compare does not have the source the base report was made from, " +
	"so it cannot leave the inline test modules out of it; compare against the recorded history (coverctl trend) " +
	"or compare with a config that does not set rust.exclude_inline_tests")

// parserFor returns the parser the configuration asks for.
func parserFor(parser ProfileParser, cfg Config, moduleRoot string) (ProfileParser, error) {
	if !cfg.Rust.ExcludeInlineTests {
		return parser, nil
	}
	excluder, ok := parser.(InlineTestExcluder)
	if !ok {
		return nil, errors.New("rust.exclude_inline_tests is set, and this build cannot leave test modules out")
	}
	return excluder.ExcludingInlineTests(moduleRoot), nil
}

// parseAll reads the profiles as the configuration asks.
func parseAll(parser ProfileParser, cfg Config, moduleRoot string, profiles []string) (map[string]domain.CoverageStat, error) {
	parser, err := parserFor(parser, cfg, moduleRoot)
	if err != nil {
		return nil, err
	}
	return parser.ParseAll(profiles)
}

// parseComparison reads the two profiles of a comparison. The base was made
// from older sources, so with test modules left out, a base that names Rust
// files is refused rather than read against the wrong sources.
func parseComparison(parser ProfileParser, loader ConfigLoader, moduleRoot func() (string, error), opts CompareOptions) (base, head map[string]domain.CoverageStat, err error) {
	var cfg Config
	if opts.ConfigPath != "" {
		exists, err := loader.Exists(opts.ConfigPath)
		if err != nil {
			return nil, nil, err
		}
		if exists {
			if cfg, err = loader.Load(opts.ConfigPath); err != nil {
				return nil, nil, err
			}
		}
	}

	base, err = parser.Parse(opts.BaseProfile)
	if err != nil {
		return nil, nil, fmt.Errorf("parse base profile: %w", err)
	}
	if cfg.Rust.ExcludeInlineTests {
		for file := range base {
			if strings.HasSuffix(file, ".rs") {
				return nil, nil, errNoBaseSource
			}
		}
		root, err := moduleRoot()
		if err != nil {
			return nil, nil, err
		}
		if parser, err = parserFor(parser, cfg, root); err != nil {
			return nil, nil, err
		}
	}
	head, err = parser.Parse(opts.HeadProfile)
	if err != nil {
		return nil, nil, fmt.Errorf("parse head profile: %w", err)
	}
	return base, head, nil
}
