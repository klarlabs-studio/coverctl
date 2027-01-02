package application

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"go.klarlabs.de/coverctl/internal/domain"
)

// A history from before domains were recorded still holds the overall figure,
// also when only some domains are asked for.
func TestEnforceExtraGates_RatchetWithoutRecordedDomains(t *testing.T) {
	svc := &Service{}
	store := &fakeHistoryStore{hist: domain.History{Entries: []domain.HistoryEntry{{Overall: 95}}}}
	err := svc.EnforceExtraGates(resultAt(60), CheckOptions{Ratchet: true, HistoryStore: store, Domains: []string{"core"}})
	if err == nil {
		t.Fatal("a drop from 95 to 60 percent passed")
	}
}

type packageRunner struct {
	fakeRunner
	asked *[]string
}

func (r packageRunner) Run(ctx context.Context, opts RunOptions) (string, error) {
	*r.asked = opts.Packages
	return r.fakeRunner.Run(ctx, opts)
}

// The packages named are tested; an incremental check tests what changed; any
// other check tests everything.
func TestCheckResultChoosesThePackagesToTest(t *testing.T) {
	for name, tc := range map[string]struct {
		opts CheckOptions
		want []string
	}{
		"everything":            {CheckOptions{}, nil},
		"named":                 {CheckOptions{Packages: []string{"./api"}}, []string{"./api"}},
		"named before changed":  {CheckOptions{Packages: []string{"./api"}, Incremental: true}, []string{"./api"}},
		"only what has changed": {CheckOptions{Incremental: true}, []string{"./internal/core"}},
	} {
		var asked []string
		svc := &Service{
			ConfigLoader:   fakeConfigLoader{exists: true, cfg: Config{Policy: domain.Policy{Domains: []domain.Domain{{Name: "core", Match: []string{"./internal/core/..."}}}}}},
			DomainResolver: fakeResolver{dirs: map[string][]string{"core": {"internal/core"}}, moduleRoot: "/project", modulePath: "example.test/p"},
			CoverageRunner: packageRunner{asked: &asked},
			ProfileParser:  fakeParser{stats: map[string]domain.CoverageStat{"example.test/p/internal/core/a.go": {Covered: 9, Total: 10}}},
			DiffProvider:   fakeDiffProvider{files: []string{"internal/core/a.go"}},
		}
		if _, err := svc.CheckResult(context.Background(), tc.opts); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !reflect.DeepEqual(asked, tc.want) {
			t.Errorf("%s: tested %q, want %q", name, asked, tc.want)
		}
	}
}

// Files that an annotation puts into one domain are added up.
func TestAggregateByDomainAddsUpAnnotatedFiles(t *testing.T) {
	files := map[string]domain.CoverageStat{"a.go": {Covered: 1, Total: 4}, "b.go": {Covered: 3, Total: 5}}
	annotations := map[string]Annotation{"a.go": {Domain: "core"}, "b.go": {Domain: "core"}}
	got := AggregateByDomain(files, nil, nil, "", "", annotations)
	if got["core"] != (domain.CoverageStat{Covered: 4, Total: 9}) {
		t.Fatalf("%+v", got)
	}
}

// Two names of one file are one file with the lines of both.
func TestNormalizeCoverageMapAddsUpOneFile(t *testing.T) {
	got := normalizeCoverageMap(map[string]domain.CoverageStat{"a.go": {Covered: 1, Total: 4}, "./a.go": {Covered: 3, Total: 5}}, "", "")
	if want := map[string]domain.CoverageStat{"a.go": {Covered: 4, Total: 9}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v", got)
	}
}

// A file rule holds for an annotated file that is not ignored, and a file
// exactly at its minimum passes.
func TestFileRulesAtTheMinimumAndWithAnnotations(t *testing.T) {
	files := map[string]domain.CoverageStat{"a.go": {Covered: 8, Total: 10}}
	rules := []domain.FileRule{{Match: []string{"*.go"}, Min: 80}}
	results, passed := evaluateFileRules(files, rules, nil, map[string]Annotation{"a.go": {Domain: "core"}})
	if !passed || len(results) != 1 || results[0].Status != domain.StatusPass {
		t.Fatalf("passed=%v %+v", passed, results)
	}
}

// A domain nothing was measured in is not judged.
func TestFilterPolicyDomainsLeavesOutTheUnmeasured(t *testing.T) {
	domains := []domain.Domain{{Name: "measured"}, {Name: "empty"}, {Name: "absent"}}
	got := filterPolicyDomains(domains, map[string]domain.CoverageStat{"measured": {Total: 1}, "empty": {}})
	if len(got) != 1 || got[0].Name != "measured" {
		t.Fatalf("%+v", got)
	}
}

// A comparison reads the config it is given: with test modules left out, a
// base that names Rust files is refused.
func TestParseComparisonReadsTheConfigGiven(t *testing.T) {
	parser := fakeParser{stats: map[string]domain.CoverageStat{"src/lib.rs": {Total: 1}}}
	loader := fakeConfigLoader{exists: true, cfg: Config{Rust: RustConfig{ExcludeInlineTests: true}}}
	_, _, err := parseComparison(parser, loader, func() (string, error) { return "/project", nil }, CompareOptions{ConfigPath: ".coverctl.yaml"})
	if !errors.Is(err, errNoBaseSource) {
		t.Fatalf("got %v", err)
	}
}
