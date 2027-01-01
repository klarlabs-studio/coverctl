package cli

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type releases struct{ asked int }

func (r *releases) RoundTrip(req *http.Request) (*http.Response, error) {
	r.asked++
	body := `{"tag_name":"v9.0.0"}`
	if strings.Contains(req.URL.Path, "security-advisories") {
		body = `[{"vulnerabilities":[{"patched_versions":"8.0.0"}]}]`
	}
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
}

// releasedAtTerminal is a released build run by a person, with no CI around.
func releasedAtTerminal(t *testing.T) (r *releases, configDir string) {
	t.Helper()
	config := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	for _, name := range noCheckWhenSet {
		t.Setenv(name, "")
		_ = os.Unsetenv(name)
	}
	t.Setenv("COVERCTL_UPDATE_CHECK", "")
	r = &releases{}
	version, terminal, transport := Version, atTerminal, releaseTransport
	Version, atTerminal, releaseTransport = "7.0.0", func() bool { return true }, r
	t.Cleanup(func() { Version, atTerminal, releaseTransport = version, terminal, transport })
	return r, filepath.Join(config, "coverctl")
}

func coverctl(args ...string) (stdout, stderr string) {
	var out, errb bytes.Buffer
	Run(append([]string{"coverctl"}, args...), &out, &errb, fakeService{})
	return out.String(), errb.String()
}

func TestVersion_SaysANewerReleaseOnStderr(t *testing.T) {
	releasedAtTerminal(t)
	out, errb := coverctl("version")
	if !strings.HasPrefix(out, "coverctl version 7.0.0\n") || strings.Contains(out, "is out") || errb != "coverctl 9.0.0 is out, you have 7.0.0; a release in between fixes a security problem\n" {
		t.Errorf("%q %q", out, errb)
	}
	out, errb = coverctl("version", "--json")
	if errb != "" || !strings.Contains(out, `"version":"7.0.0"`) ||
		!strings.Contains(out, `"update_check":{"status":"update_available","current":"7.0.0","latest":"9.0.0","security_fix":true}`) {
		t.Errorf("%q %q", out, errb)
	}
}

func TestVersion_AsksNothing(t *testing.T) {
	env := func(name, value string) func(*testing.T, string) {
		return func(t *testing.T, _ string) { t.Setenv(name, value) }
	}
	setting := func(content string) func(*testing.T, string) {
		return func(t *testing.T, dir string) {
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	for name, arrange := range map[string]func(*testing.T, string){
		"the variable":          env("COVERCTL_UPDATE_CHECK", "off"),
		"the setting":           setting("update_check: false\n"),
		"an unreadable setting": setting("update_check: [\n"),
		"a misspelled setting":  setting("update_chek: false\n"),
		"CI":                    env("CI", ""),
		"another CI":            env("GITHUB_ACTIONS", "true"),
		"a git hook":            env("GIT_INDEX_FILE", "x"),
		"no terminal":           func(*testing.T, string) { atTerminal = func() bool { return false } },
		"a development build":   func(*testing.T, string) { Version = "dev" },
	} {
		t.Run(name, func(t *testing.T) {
			r, dir := releasedAtTerminal(t)
			arrange(t, dir)
			_, errb := coverctl("version")
			out, _ := coverctl("version", "--json")
			if errb != "" || r.asked != 0 || !strings.Contains(out, `"update_check":{"status":"not_checked"}`) {
				t.Errorf("%q %q, %d requests", errb, out, r.asked)
			}
		})
	}
}

// A user config that says nothing leaves the check on.
func TestVersion_AsksWithAConfigThatSaysNothing(t *testing.T) {
	for name, content := range map[string]string{
		"empty": "", "only comments": "# my settings\n# update_check: false\n", "blank lines": "\n\n", "a document marker": "---\n",
	} {
		t.Run(name, func(t *testing.T) {
			r, dir := releasedAtTerminal(t)
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, errb := coverctl("version"); !strings.Contains(errb, "is out") || r.asked == 0 {
				t.Errorf("%q, %d requests", errb, r.asked)
			}
		})
	}
}

// A run asked to be quiet, or to behave as in CI, asks nothing and prints no
// notice.
func TestQuietAndCIRunsAskNothing(t *testing.T) {
	for _, flag := range []string{"-q", "--quiet", "--ci"} {
		t.Run(flag, func(t *testing.T) {
			r, _ := releasedAtTerminal(t)
			t.Chdir(t.TempDir())
			_, errb := coverctl(flag, "version")
			out, _ := coverctl(flag, "version", "--json")
			_, derr := coverctl(flag, "mcp", "doctor")
			if strings.Contains(errb+derr, "is out") || r.asked != 0 || !strings.Contains(out, `"update_check":{"status":"not_checked"}`) {
				t.Errorf("%q %q %q, %d requests", errb, out, derr, r.asked)
			}
		})
	}
}

// mcp doctor says it too, on stderr, and writes nothing into the project.
func TestMCPDoctor_SaysANewerRelease(t *testing.T) {
	releasedAtTerminal(t)
	project := t.TempDir()
	t.Chdir(project)
	out, errb := coverctl("mcp", "doctor")
	if !strings.Contains(errb, "coverctl 9.0.0 is out, you have 7.0.0") || strings.Contains(out, "is out") {
		t.Errorf("%q %q", out, errb)
	}
	_ = filepath.WalkDir(project, func(path string, _ os.DirEntry, _ error) error {
		if strings.Contains(path, "release-check") {
			t.Errorf("written into the project: %s", path)
		}
		return nil
	})
}

// Only version and mcp doctor ask: the command that checks coverage and the MCP
// server cannot.
func TestOnlyVersionAndDoctorCanAsk(t *testing.T) {
	asking := map[string]bool{"update_notice.go": true, "cmd_mcp_doctor.go": true}
	for _, dir := range []string{".", "../mcp", "../application"} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			data, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil || strings.HasSuffix(e.Name(), "_test.go") || asking[e.Name()] {
				continue
			}
			if strings.Contains(string(data), "printReleaseNotice(") && e.Name() != "cli.go" || strings.Contains(string(data), "releasecheck") && e.Name() != "cli.go" {
				t.Errorf("%s reaches the release check", e.Name())
			}
		}
	}
}
