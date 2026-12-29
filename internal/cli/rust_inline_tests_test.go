package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The library has four product lines, two of them covered, and a test module
// whose four lines are all covered.
const rustLib = "pub fn a() {\n}\npub fn b() {\n}\n#[cfg(test)]\nmod tests {\n    fn t() {\n    }\n}\n"

func rustReport(file string) string {
	return "SF:" + file + "\nDA:1,1\nDA:2,1\nDA:3,0\nDA:4,0\nDA:6,1\nDA:7,1\nDA:8,1\nDA:9,1\nLF:8\nLH:6\nend_of_record\n"
}

func rustProject(t *testing.T, setting, report string) {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	files := map[string]string{
		"Cargo.toml":     "[package]\nname = \"demo\"\nversion = \"0.1.0\"\n",
		"src/lib.rs":     rustLib,
		"lcov.info":      report,
		".coverctl.yaml": "version: 1\nlanguage: rust\npolicy:\n  default:\n    min: 40\n  domains:\n    - name: core\n      match: [\"src/**\"]\n" + setting,
	}
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// runCoverctl returns the exit code and everything the command wrote: the
// service writes its results to the file it was built with.
func runCoverctl(t *testing.T, args ...string) (int, string) {
	t.Helper()
	out, err := os.CreateTemp(t.TempDir(), "out")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = out.Close() })
	var stdout, stderr bytes.Buffer
	code := Run(append([]string{"coverctl"}, args...), &stdout, &stderr, BuildService(out))
	written, err := os.ReadFile(out.Name())
	if err != nil {
		t.Fatal(err)
	}
	return code, string(written) + stdout.String() + stderr.String()
}

const inlineOn = "rust:\n  exclude_inline_tests: true\n"

func TestRustInlineTestModules(t *testing.T) {
	commands := map[string][]string{
		"check":  {"check", "--from-profile", "--profile", "lcov.info"},
		"report": {"report", "--profile", "lcov.info"},
	}
	for name, args := range commands {
		t.Run(name+" counts them by default", func(t *testing.T) {
			rustProject(t, "", rustReport("src/lib.rs"))
			code, out := runCoverctl(t, args...)
			if code != 0 || !strings.Contains(out, "75.0%") {
				t.Fatalf("exit %d, want 75.0%%:\n%s", code, out)
			}
		})
		t.Run(name+" leaves them out when set", func(t *testing.T) {
			rustProject(t, inlineOn, rustReport("src/lib.rs"))
			code, out := runCoverctl(t, args...)
			if code != 0 || !strings.Contains(out, "50.0%") {
				t.Fatalf("exit %d, want 50.0%%:\n%s", code, out)
			}
		})
	}

	t.Run("a report whose source is missing is refused", func(t *testing.T) {
		rustProject(t, inlineOn, rustReport("src/gone.rs"))
		code, out := runCoverctl(t, commands["check"]...)
		if code == 0 || !strings.Contains(out, "src/gone.rs") {
			t.Fatalf("exit %d, want a refusal naming src/gone.rs:\n%s", code, out)
		}
	})

	t.Run("a report that is not LCOV is refused", func(t *testing.T) {
		rustProject(t, inlineOn, `<?xml version="1.0"?><coverage><packages><package><classes><class filename="src/lib.rs"><lines><line number="1" hits="1"/></lines></class></classes></package></packages></coverage>`)
		code, out := runCoverctl(t, commands["check"]...)
		if code == 0 || !strings.Contains(out, "LCOV") {
			t.Fatalf("exit %d, want a refusal asking for LCOV:\n%s", code, out)
		}
	})

	t.Run("compare refuses without the old source", func(t *testing.T) {
		rustProject(t, inlineOn, rustReport("src/lib.rs"))
		code, out := runCoverctl(t, "compare", "--base", "lcov.info", "--head", "lcov.info")
		if code == 0 || !strings.Contains(out, "source the base report was made from") {
			t.Fatalf("exit %d, want a refusal:\n%s", code, out)
		}
	})

	t.Run("compare is as before by default", func(t *testing.T) {
		rustProject(t, "", rustReport("src/lib.rs"))
		code, out := runCoverctl(t, "compare", "--base", "lcov.info", "--head", "lcov.info")
		if code != 0 || !strings.Contains(out, "75.0%") {
			t.Fatalf("exit %d, want 75.0%%:\n%s", code, out)
		}
	})
}

// A report may name one file with and without "./", as merged reports do. Both
// names are the same file: one entry, and both lose their test lines.
func TestRustInlineTestModulesOneFileUnderTwoNames(t *testing.T) {
	rustProject(t, inlineOn+"files:\n  - match: [\"src/*.rs\"]\n    min: 40\n",
		rustReport("src/lib.rs")+rustReport("./src/lib.rs"))
	code, out := runCoverctl(t, "check", "--from-profile", "--profile", "lcov.info", "-o", "json")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	var result struct {
		Domains []struct{ Covered, Total int }
		Files   []struct {
			File           string
			Covered, Total int
		}
	}
	if err := json.Unmarshal([]byte(out), &result); err != nil {
		t.Fatalf("%v:\n%s", err, out)
	}
	if len(result.Files) != 1 || result.Files[0].File != "src/lib.rs" {
		t.Fatalf("want one entry for src/lib.rs, got %+v", result.Files)
	}
	// Four product lines, two covered, under each of the two names.
	if got := result.Files[0]; got.Covered != 4 || got.Total != 8 {
		t.Errorf("got %d of %d lines, want 4 of 8", got.Covered, got.Total)
	}
}
