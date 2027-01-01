package lcov

import (
	"os"
	"path/filepath"
	"testing"

	"go.klarlabs.de/coverctl/internal/domain"
)

func TestExcludingTestModulesKeepsOtherFilesAsTheyAre(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	write := func(path, content string) string {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	plain := write(filepath.Join(root, "plain.rs"), "pub fn a() {}\n")
	tested := write(filepath.Join(root, "tested.rs"), "pub fn a() {}\n#[cfg(test)]\nmod tests {}\n")
	foreign := write(filepath.Join(outside, "dep.rs"), "#[cfg(test)]\nmod tests {\n}\n")

	// Each record states totals above what its DA lines add up to.
	record := func(file string) string {
		return "SF:" + file + "\nDA:1,1\nDA:3,1\nLF:10\nLH:5\nend_of_record\n"
	}
	profile := write(filepath.Join(root, "lcov.info"), record(plain)+record(tested)+record(foreign))

	got, err := New().ExcludingTestModules(root).Parse(profile)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]domain.CoverageStat{
		plain:   {Covered: 5, Total: 10},
		tested:  {Covered: 1, Total: 1},
		foreign: {Covered: 5, Total: 10},
	}
	for file, stat := range want {
		if got[file] != stat {
			t.Errorf("%s: got %+v, want %+v", filepath.Base(file), got[file], stat)
		}
	}
}
