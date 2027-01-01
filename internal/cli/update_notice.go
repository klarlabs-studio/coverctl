package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/mattn/go-isatty"
	"gopkg.in/yaml.v3"

	"go.klarlabs.de/coverctl/internal/infrastructure/releasecheck"
)

// noCheckWhenSet are the variables that mean CI or a git hook. With any of
// them set, whatever its value, nothing is asked (#175).
var noCheckWhenSet = []string{
	"CI", "CONTINUOUS_INTEGRATION", "GITHUB_ACTIONS", "GITLAB_CI", "JENKINS_URL", "TF_BUILD",
	"BUILDKITE", "CIRCLECI", "TRAVIS", "TEAMCITY_VERSION", "DRONE", "BITBUCKET_BUILD_NUMBER",
	"GIT_DIR", "GIT_INDEX_FILE", "GIT_PREFIX",
}

// Seams for tests: whether a person is at a terminal, and the way out.
var (
	atTerminal = func() bool {
		return terminal(os.Stdin) && terminal(os.Stderr)
	}
	releaseTransport http.RoundTripper
)

func terminal(f *os.File) bool {
	return isatty.IsTerminal(f.Fd()) || isatty.IsCygwinTerminal(f.Fd())
}

type noReleaseCheck struct{}

// quietly is ctx for a run the caller asked to be quiet, or to behave as in CI:
// it asks about no release and says nothing of one.
func quietly(ctx context.Context, global GlobalOptions) context.Context {
	if global.IsQuiet() {
		return context.WithValue(ctx, noReleaseCheck{}, true)
	}
	return ctx
}

// releaseNotice is what is known about a newer release, for version and doctor
// and mcp doctor alone: never while coverctl measures or checks, and never in
// the MCP server.
func releaseNotice(ctx context.Context) releasecheck.Result {
	unchecked := releasecheck.Result{Status: releasecheck.NotChecked}
	if ctx.Value(noReleaseCheck{}) != nil {
		return unchecked
	}
	switch strings.ToLower(strings.TrimSpace(os.Getenv("COVERCTL_UPDATE_CHECK"))) {
	case "off", "false", "0":
		return unchecked
	}
	set := func(name string) bool { _, ok := os.LookupEnv(name); return ok }
	if !atTerminal() || slices.ContainsFunc(noCheckWhenSet, set) || !updateCheckSetting() {
		return unchecked
	}
	dir, err := userDir("XDG_CACHE_HOME", os.UserCacheDir)
	if err != nil {
		return unchecked
	}
	return releasecheck.Check(ctx, dir, Version, releaseTransport)
}

// userDir is coverctl's folder under the user's directory: the XDG one where it is
// set, else the system's.
func userDir(xdg string, system func() (string, error)) (string, error) {
	if dir := os.Getenv(xdg); filepath.IsAbs(dir) {
		return filepath.Join(dir, "coverctl"), nil
	}
	dir, err := system()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "coverctl"), nil
}

// updateCheckSetting reads update_check from the user's own config.yaml, never
// from a project. A file that cannot be read with certainty, or holds a key
// coverctl does not know, switches the check off: what it would have said is not
// known.
func updateCheckSetting() bool {
	dir, err := userDir("XDG_CONFIG_HOME", os.UserConfigDir)
	if err != nil {
		return false
	}
	data, err := os.ReadFile(filepath.Join(dir, "config.yaml"))
	if errors.Is(err, fs.ErrNotExist) {
		return true
	}
	var settings struct {
		UpdateCheck *bool `yaml:"update_check"`
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err != nil {
		return false
	}
	// A file that holds no document, such as comments alone, says nothing.
	if err := decoder.Decode(&settings); err != nil && !errors.Is(err, io.EOF) {
		return false
	}
	return settings.UpdateCheck == nil || *settings.UpdateCheck
}

// printReleaseNotice adds one line when a newer release is out. It goes to
// stderr, so what other programs read stays as it is.
func printReleaseNotice(ctx context.Context, stderr io.Writer) {
	r := releaseNotice(ctx)
	if r.Status != releasecheck.Available {
		return
	}
	security := ""
	if r.SecurityFix {
		security = "; a release in between fixes a security problem"
	}
	_, _ = fmt.Fprintf(stderr, "coverctl %s is out, you have %s%s\n", r.Latest, r.Current, security)
}

// runVersion handles `coverctl version [--json]`.
func runVersion(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if slices.Contains(args, "--json") {
		if err := json.NewEncoder(stdout).Encode(struct {
			Version     string              `json:"version"`
			Commit      string              `json:"commit"`
			Date        string              `json:"date"`
			UpdateCheck releasecheck.Result `json:"update_check"`
		}{Version, Commit, Date, releaseNotice(ctx)}); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}
	printVersion(stdout)
	printReleaseNotice(ctx, stderr)
	return 0
}
