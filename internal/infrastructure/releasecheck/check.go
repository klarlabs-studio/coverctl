// Package releasecheck asks the public release source whether a newer coverctl
// is out (#175). It only tells: nothing is downloaded or installed.
//
// It asks two public addresses of coverctl's repository, the latest release and
// the published security advisories, at most once a day, and keeps what it
// learned in the user's cache directory, never in a project. The requests carry nothing
// about the user, the machine or the project. Only version numbers are taken
// from the answers.
package releasecheck

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	repository    = "https://api.github.com/repos/klarlabs-studio/coverctl"
	latestURL     = repository + "/releases/latest"
	advisoriesURL = repository + "/security-advisories?per_page=100"

	cacheName = "release-check.json"
	lockName  = "release-check.lock"
	maxReply  = 1 << 20
	// abandoned is when a lock is taken to be left over from a killed run.
	abandoned = time.Minute
	interval  = 24 * time.Hour
	// patience is for both requests together: the command waits no longer.
	patience = 2 * time.Second
)

// States of a check. Up to date is said only after a check that worked.
const (
	NotChecked = "not_checked"
	Available  = "update_available"
	UpToDate   = "up_to_date"
)

// Result is what a check knows.
type Result struct {
	Status  string `json:"status"`
	Current string `json:"current,omitempty"`
	Latest  string `json:"latest,omitempty"`
	// SecurityFix is set when a release after Current, up to Latest, fixes a
	// published security advisory. Unset also when that could not be learned.
	SecurityFix bool `json:"security_fix,omitempty"`
}

type cache struct {
	AttemptedAt time.Time `json:"attempted_at"`
	Latest      string    `json:"latest,omitempty"`
	Fixed       []string  `json:"security_fixes_in,omitempty"`
}

// Check reports whether a release newer than current is out, from dir's cache
// or, once a day, from the release source. Anything that goes wrong is
// NotChecked and no error: the command asking works as before. A build that is
// not a stable release is not compared, and nothing is asked for it. A nil
// transport uses the standard proxy settings.
func Check(ctx context.Context, dir, current string, transport http.RoundTripper) Result {
	unchecked := Result{Status: NotChecked}
	installed, ok := parse(current)
	if !ok || !filepath.IsAbs(dir) || os.MkdirAll(dir, 0o700) != nil {
		return unchecked
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return unchecked
	}
	defer func() { _ = root.Close() }()
	if fi, err := root.Lstat(lockName); err == nil && time.Since(fi.ModTime()) > abandoned {
		_ = root.Remove(lockName)
	}
	// One asks at a time; another run meanwhile says nothing.
	lock, err := root.OpenFile(lockName, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return unchecked
	}
	_ = lock.Close()
	defer func() { _ = root.Remove(lockName) }()

	known := read(root)
	if since := time.Since(known.AttemptedAt); since < 0 || since >= interval {
		// The attempt is recorded first, so a slow or interrupted one counts.
		known = cache{AttemptedAt: time.Now().UTC()}
		if write(root, known) != nil {
			return unchecked
		}
		ask(ctx, transport, &known)
		if write(root, known) != nil {
			return unchecked
		}
	}
	latest, ok := parse(known.Latest)
	if !ok {
		return unchecked
	}
	res := Result{Status: UpToDate, Current: installed.String(), Latest: latest.String()}
	if !latest.after(installed) {
		return res
	}
	res.Status = Available
	for _, fixed := range known.Fixed {
		if v, ok := parse(fixed); ok && v.after(installed) && !v.after(latest) {
			res.SecurityFix = true
		}
	}
	return res
}

// ask fills known from the release source.
func ask(ctx context.Context, transport http.RoundTripper, known *cache) {
	if transport == nil {
		transport = &http.Transport{Proxy: http.ProxyFromEnvironment, DisableKeepAlives: true, MaxResponseHeaderBytes: 64 << 10}
	}
	client := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()

	var release struct {
		Tag        string `json:"tag_name"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
	}
	if get(ctx, client, latestURL, &release) != nil || release.Draft || release.Prerelease {
		return
	}
	latest, ok := parse(release.Tag)
	if !ok {
		return
	}
	known.Latest = latest.String()
	var advisories []struct {
		Vulnerabilities []struct {
			Patched string `json:"patched_versions"`
		} `json:"vulnerabilities"`
	}
	if get(ctx, client, advisoriesURL, &advisories) != nil {
		return
	}
	for _, a := range advisories {
		for _, v := range a.Vulnerabilities {
			known.Fixed = append(known.Fixed, versionIn.FindAllString(v.Patched, 8)...)
		}
	}
}

func get(ctx context.Context, client *http.Client, url string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "release-check")
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return errors.New(res.Status)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxReply+1))
	if err != nil {
		return err
	}
	if len(body) > maxReply {
		return errors.New("the answer is too large")
	}
	return json.Unmarshal(body, into)
}

// read is what dir keeps, and nothing when it cannot be read.
func read(root *os.Root) cache {
	var c cache
	if fi, err := root.Lstat(cacheName); err != nil || !fi.Mode().IsRegular() || fi.Size() > maxReply {
		return cache{}
	}
	body, err := root.ReadFile(cacheName)
	if err != nil || json.Unmarshal(body, &c) != nil {
		return cache{}
	}
	return c
}

func write(root *os.Root, c cache) error {
	body, err := json.Marshal(c)
	if err != nil {
		return err
	}
	// Under the lock, so one temporary name is enough.
	const next = cacheName + ".next"
	_ = root.Remove(next)
	if err := root.WriteFile(next, body, 0o600); err != nil {
		return err
	}
	return root.Rename(next, cacheName)
}

var (
	stable    = regexp.MustCompile(`^v?(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$`)
	versionIn = regexp.MustCompile(`\d{1,9}\.\d{1,9}\.\d{1,9}`)
)

// version is a stable release number.
type version [3]string

func parse(s string) (version, bool) {
	m := stable.FindStringSubmatch(s)
	if m == nil {
		return version{}, false
	}
	return version{m[1], m[2], m[3]}, true
}

func (v version) String() string { return strings.Join(v[:], ".") }

// after reports whether v is a later release than o. Neither part has a
// leading zero, so a longer number is a larger one.
func (v version) after(o version) bool {
	for i := range v {
		if len(v[i]) != len(o[i]) {
			return len(v[i]) > len(o[i])
		}
		if v[i] != o[i] {
			return v[i] > o[i]
		}
	}
	return false
}
