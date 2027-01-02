package parsers

import (
	"os"
	"path/filepath"
	"testing"

	"go.klarlabs.de/coverctl/internal/application"
)

// With inline tests left out, only a report that names lines can hold Rust
// files. Without the option every report is read as it is.
func TestRegistryExcludingInlineTests(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	cobertura := func(name, file string) string {
		return write(name, `<?xml version="1.0"?><coverage><packages><package><classes><class filename="`+file+`"><lines><line number="1" hits="1"/></lines></class></classes></package></packages></coverage>`)
	}
	rust := cobertura("rust.xml", "src/lib.rs")
	other := cobertura("other.xml", "src/a.py")
	lines := write("lcov.info", "SF:src/lib.rs\nDA:1,1\nend_of_record\nSF:src/gone.c\nDA:1,1\nend_of_record\n")
	write("src.rs", "")
	if err := os.MkdirAll(filepath.Join(dir, "src"), 0o700); err != nil {
		t.Fatal(err)
	}
	write("src/lib.rs", "pub fn a() {}\n")

	plain := NewRegistry()
	excluding := plain.ExcludingInlineTests(dir)
	for name, tc := range map[string]struct {
		parser  application.ProfileParser
		report  string
		refused bool
	}{
		"rust without line names":        {excluding, rust, true},
		"another language":               {excluding, other, false},
		"rust with line names":           {excluding, lines, false},
		"option off, rust without names": {plain, rust, false},
		"option off, rust with names":    {plain, lines, false},
	} {
		if _, err := tc.parser.Parse(tc.report); (err != nil) != tc.refused {
			t.Errorf("%s: %v", name, err)
		}
	}
}
