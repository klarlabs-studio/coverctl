package releasecheck

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Both requests share a limit of two seconds.
func TestCheck_GivesTheSourceTwoSeconds(t *testing.T) {
	asked := 0
	s := roundTrip(func(r *http.Request) (*http.Response, error) {
		asked++
		deadline, ok := r.Context().Deadline()
		if left := time.Until(deadline); !ok || left <= time.Second || left > 2*time.Second {
			t.Errorf("request %d: limit set %v, %v left", asked, ok, left)
		}
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(release))}, nil
	})
	Check(context.Background(), t.TempDir(), "0.61.0", s)
	if asked != 2 {
		t.Fatalf("%d requests", asked)
	}
}

// A draft or a prerelease is no release to tell of, whatever its tag.
func TestCheck_LeavesOutDraftsAndPrereleases(t *testing.T) {
	for _, latest := range []string{
		`{"tag_name":"v0.62.0","draft":true}`,
		`{"tag_name":"v0.62.0","prerelease":true}`,
	} {
		s := &source{latest: latest, advisories: "[]"}
		if got := Check(context.Background(), t.TempDir(), "0.61.0", s); got.Status != NotChecked || len(s.asked) != 1 {
			t.Errorf("%s: %+v after %d requests", latest, got, len(s.asked))
		}
	}
}

// A run that was killed leaves its lock behind; a younger one is in use.
func TestCheck_TakesOverOnlyAnAbandonedLock(t *testing.T) {
	for name, tc := range map[string]struct {
		age  time.Duration
		want string
	}{
		"in use":    {0, NotChecked},
		"abandoned": {time.Hour, Available},
	} {
		dir := t.TempDir()
		lock := filepath.Join(dir, lockName)
		if err := os.WriteFile(lock, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		then := time.Now().Add(-tc.age)
		if err := os.Chtimes(lock, then, then); err != nil {
			t.Fatal(err)
		}
		s := &source{latest: release, advisories: "[]"}
		if got := Check(context.Background(), dir, "0.61.0", s); got.Status != tc.want {
			t.Errorf("%s: %+v, want %s", name, got, tc.want)
		}
	}
}
