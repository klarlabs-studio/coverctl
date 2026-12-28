package config

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadRustSetting(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "base.yaml")
	child := filepath.Join(dir, "child.yaml")
	for path, content := range map[string]string{
		base:  "version: 1\nrust:\n  exclude_inline_tests: true\n",
		child: "version: 1\nextends: base.yaml\n",
	} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{base, child} {
		cfg, err := Loader{}.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		if !cfg.Rust.ExcludeInlineTests {
			t.Errorf("%s: setting not read", filepath.Base(path))
		}
		var out bytes.Buffer
		if err := Write(&out, cfg); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), "exclude_inline_tests: true") {
			t.Errorf("%s: setting lost on write:\n%s", filepath.Base(path), out.String())
		}
	}
}
