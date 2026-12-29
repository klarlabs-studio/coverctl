// Package parsers provides a unified registry for coverage profile parsers.
//
// The registry automatically detects profile formats and selects the appropriate parser.
package parsers

import (
	"fmt"
	"maps"
	"path/filepath"
	"strings"

	"go.klarlabs.de/coverctl/internal/application"
	"go.klarlabs.de/coverctl/internal/domain"
	"go.klarlabs.de/coverctl/internal/infrastructure/coverprofile"
	"go.klarlabs.de/coverctl/internal/infrastructure/parsers/cobertura"
	"go.klarlabs.de/coverctl/internal/infrastructure/parsers/detector"
	"go.klarlabs.de/coverctl/internal/infrastructure/parsers/jacoco"
	"go.klarlabs.de/coverctl/internal/infrastructure/parsers/lcov"
)

// Registry manages multiple profile parsers and auto-detects formats.
type Registry struct {
	detector *detector.Detector
	parsers  map[application.Format]application.ProfileParser
	// excludingTests refuses reports whose test lines cannot be left out.
	excludingTests bool
}

// ExcludingInlineTests returns a registry that does not count the inline test
// modules of Rust files, read from under root. Only LCOV reports name the lines
// that takes; another report that holds Rust files is refused.
func (r *Registry) ExcludingInlineTests(root string) application.ProfileParser {
	byFormat := maps.Clone(r.parsers)
	byFormat[application.FormatLCOV] = lcov.New().ExcludingTestModules(root)
	return &Registry{detector: r.detector, parsers: byFormat, excludingTests: true}
}

// NewRegistry creates a new parser registry with all supported parsers.
func NewRegistry() *Registry {
	return &Registry{
		detector: detector.New(),
		parsers: map[application.Format]application.ProfileParser{
			application.FormatGo:        coverprofile.Parser{},
			application.FormatLCOV:      lcov.New(),
			application.FormatCobertura: cobertura.New(),
			application.FormatJaCoCo:    jacoco.New(),
		},
	}
}

// Format returns the auto format, since the registry handles all formats.
func (r *Registry) Format() application.Format {
	return application.FormatAuto
}

// Parse parses a coverage profile, auto-detecting the format.
func (r *Registry) Parse(path string) (map[string]domain.CoverageStat, error) {
	format, err := r.detector.DetectFormat(path)
	if err != nil {
		return nil, fmt.Errorf("detect format: %w", err)
	}

	parser, err := r.getParser(format, path)
	if err != nil {
		return nil, err
	}

	stats, err := parser.Parse(path)
	if err != nil {
		return nil, err
	}
	if r.excludingTests && parser.Format() != application.FormatLCOV {
		for file := range stats {
			if strings.HasSuffix(file, ".rs") {
				return nil, fmt.Errorf("rust.exclude_inline_tests needs an LCOV report: %s is %s and names %s", path, parser.Format(), file)
			}
		}
	}
	return stats, nil
}

// ParseAll parses multiple profiles, potentially with different formats.
func (r *Registry) ParseAll(paths []string) (map[string]domain.CoverageStat, error) {
	merged := make(map[string]domain.CoverageStat)

	for _, path := range paths {
		stats, err := r.Parse(path)
		if err != nil {
			return nil, err
		}

		for file, stat := range stats {
			existing := merged[file]
			existing.Total += stat.Total
			existing.Covered += stat.Covered
			merged[file] = existing
		}
	}

	return merged, nil
}

// ParseWithFormat parses a profile using a specific format (no auto-detection).
func (r *Registry) ParseWithFormat(path string, format application.Format) (map[string]domain.CoverageStat, error) {
	parser, ok := r.parsers[format]
	if !ok {
		return nil, fmt.Errorf("unsupported format: %s", format)
	}
	return parser.Parse(path)
}

// getParser returns the appropriate parser for a detected format.
// When format is unknown, it uses language detection to select the
// appropriate parser before falling back to Go format.
func (r *Registry) getParser(format application.Format, path string) (application.ProfileParser, error) {
	if format == application.FormatAuto {
		// Try language-aware format selection based on project directory
		projectDir := filepath.Dir(path)
		if lang, err := r.detector.DetectLanguage(projectDir); err == nil && lang != application.LanguageAuto {
			if defaultFormat := r.detector.GetDefaultFormat(lang); defaultFormat != application.FormatAuto {
				format = defaultFormat
			}
		}
	}

	// Final fallback to Go format
	if format == application.FormatAuto {
		format = application.FormatGo
	}

	parser, ok := r.parsers[format]
	if !ok {
		return nil, fmt.Errorf("no parser available for format: %s", format)
	}

	return parser, nil
}

// SupportedFormats returns a list of all supported formats.
func (r *Registry) SupportedFormats() []application.Format {
	formats := make([]application.Format, 0, len(r.parsers))
	for format := range r.parsers {
		formats = append(formats, format)
	}
	return formats
}

// DetectLanguage detects the programming language of a project.
func (r *Registry) DetectLanguage(projectDir string) (application.Language, error) {
	return r.detector.DetectLanguage(projectDir)
}

// GetDefaultProfilePaths returns common coverage profile paths for a language.
func (r *Registry) GetDefaultProfilePaths(lang application.Language) []string {
	return r.detector.GetDefaultProfilePaths(lang)
}

// GetDefaultFormat returns the default coverage format for a language.
func (r *Registry) GetDefaultFormat(lang application.Language) application.Format {
	return r.detector.GetDefaultFormat(lang)
}
