package application

import (
	"context"
	"errors"
	"strings"
	"testing"

	"go.klarlabs.de/coverctl/internal/domain"
)

// fakeHistoryStore is a minimal HistoryStore for exercising the ratchet gate.
type fakeHistoryStore struct {
	hist    domain.History
	loadErr error
}

func (f *fakeHistoryStore) Load() (domain.History, error)    { return f.hist, f.loadErr }
func (f *fakeHistoryStore) Save(domain.History) error        { return nil }
func (f *fakeHistoryStore) Append(domain.HistoryEntry) error { return nil }

// resultAt builds a Result whose OverallPercent is the given percentage.
func resultAt(percent float64) domain.Result {
	return domain.Result{
		Passed: true,
		Domains: []domain.DomainResult{
			{Domain: "core", Covered: int(percent * 10), Total: 1000},
		},
	}
}

func ptr(f float64) *float64 { return &f }

func TestEnforceExtraGates_FailUnder(t *testing.T) {
	svc := &Service{}
	// 60% overall, floor of 90 → violation.
	err := svc.EnforceExtraGates(resultAt(60), CheckOptions{FailUnder: ptr(90)})
	if err == nil {
		t.Fatal("expected fail-under violation, got nil")
	}
	// 95% overall, floor of 90 → ok.
	if err := svc.EnforceExtraGates(resultAt(95), CheckOptions{FailUnder: ptr(90)}); err != nil {
		t.Fatalf("expected no violation at 95%% vs 90 floor, got %v", err)
	}
}

// TestEnforceExtraGates_FailUnderCannotReplaceDomainMinima documents that
// FailUnder is an extra overall floor. A 0% fail-under does not rewrite
// domain Required values — repository policy remains authoritative.
func TestEnforceExtraGates_FailUnderCannotReplaceDomainMinima(t *testing.T) {
	svc := &Service{}
	result := domain.Result{
		Passed: false,
		Domains: []domain.DomainResult{
			{Domain: "core", Covered: 50, Total: 100, Percent: 50, Required: 90, Status: domain.StatusFail},
		},
	}
	if err := svc.EnforceExtraGates(result, CheckOptions{FailUnder: ptr(0)}); err != nil {
		t.Fatalf("0%% fail-under is a no-op extra gate, got %v", err)
	}
	if result.Domains[0].Required != 90 {
		t.Fatalf("FailUnder must not mutate domain Required, got %v", result.Domains[0].Required)
	}
}

func TestEnforceExtraGates_RatchetRegression(t *testing.T) {
	svc := &Service{}
	store := &fakeHistoryStore{hist: domain.History{Entries: []domain.HistoryEntry{{Overall: 95}}}}
	// Current 60% < previous 95% → regression.
	err := svc.EnforceExtraGates(resultAt(60), CheckOptions{Ratchet: true, HistoryStore: store})
	if err == nil {
		t.Fatal("expected ratchet regression violation, got nil")
	}
	// Current 95% == previous 95% → ok (no decrease).
	if err := svc.EnforceExtraGates(resultAt(95), CheckOptions{Ratchet: true, HistoryStore: store}); err != nil {
		t.Fatalf("expected no violation when coverage holds, got %v", err)
	}
}

// TestEnforceExtraGates_RatchetLoadErrorFailsClosed ensures a corrupt/unreadable
// baseline does not silently pass the ratchet gate.
func TestEnforceExtraGates_RatchetLoadErrorFailsClosed(t *testing.T) {
	svc := &Service{}
	store := &fakeHistoryStore{loadErr: errors.New("corrupt history file")}
	err := svc.EnforceExtraGates(resultAt(95), CheckOptions{Ratchet: true, HistoryStore: store})
	if err == nil {
		t.Fatal("expected ratchet to fail closed on a history-load error, got nil")
	}
}

// TestEnforceExtraGates_RatchetNoBaselinePasses documents that a first run with
// no recorded history passes (there is nothing to regress from).
func TestEnforceExtraGates_RatchetNoBaselinePasses(t *testing.T) {
	svc := &Service{}
	store := &fakeHistoryStore{hist: domain.History{}}
	if err := svc.EnforceExtraGates(resultAt(50), CheckOptions{Ratchet: true, HistoryStore: store}); err != nil {
		t.Fatalf("expected no violation with an empty baseline, got %v", err)
	}
}

func TestRatchetDetectsDomainDropDespiteOverallGain(t *testing.T) {
	store := &fakeHistoryStore{hist: domain.History{Entries: []domain.HistoryEntry{{
		Overall: 79,
		Domains: map[string]domain.DomainEntry{
			"core":  {Percent: 90},
			"other": {Percent: 77.8},
		},
	}}}}
	result := domain.Result{Passed: true, Domains: []domain.DomainResult{
		{Domain: "core", Covered: 6, Total: 10},
		{Domain: "other", Covered: 80, Total: 90},
	}}
	err := (&Service{}).EnforceExtraGates(result, CheckOptions{Ratchet: true, HistoryStore: store})
	if err == nil || !strings.Contains(err.Error(), "core") {
		t.Fatalf("overall rose from 79 to 86, but core dropped from 90 to 60: %v", err)
	}
}

func TestRatchetUsesRecordedCounts(t *testing.T) {
	cfg := Config{Version: 1, Policy: domain.Policy{Domains: []domain.Domain{{Name: "core", Match: []string{"./internal/core/..."}}}}}
	svc := analyticsTestStack(cfg, fakeParser{stats: map[string]domain.CoverageStat{"internal/core/a.go": {Covered: 2001, Total: 2500}}})
	store := &recordingStore{}
	if err := svc.Record(context.Background(), RecordOptions{ProfilePath: "coverage.out"}, store); err != nil {
		t.Fatal(err)
	}
	opts := CheckOptions{Ratchet: true, HistoryStore: store}
	if err := svc.EnforceExtraGates(resultAt(80), opts); err == nil || !strings.Contains(err.Error(), "80.04") {
		t.Fatalf("expected the drop from 80.04 to 80 despite identical rounded percentages, got %v", err)
	}
}

func TestRatchetBranchSelectsLastMatchingRecordForGateAndDelta(t *testing.T) {
	cfg := Config{Version: 1, Policy: domain.Policy{Domains: []domain.Domain{{Name: "core", Match: []string{"./internal/core/..."}}}}}
	svc := analyticsTestStack(cfg, fakeParser{stats: map[string]domain.CoverageStat{"internal/core/a.go": {Covered: 8, Total: 10}}})
	store := &fakeHistoryStore{hist: domain.History{Entries: []domain.HistoryEntry{
		{Branch: "main", Domains: map[string]domain.DomainEntry{"core": {Percent: 70}}},
		{Branch: "main", Domains: map[string]domain.DomainEntry{"core": {Percent: 85}}},
		{Branch: "pr", Domains: map[string]domain.DomainEntry{"core": {Percent: 75}}},
	}}}
	opts := CheckOptions{Ratchet: true, RatchetBranch: "main", HistoryStore: store}
	result, err := svc.CheckResult(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if delta := result.Domains[0].Delta; delta == nil || *delta != -5 {
		t.Errorf("expected delta -5 against main, got %+v", result.Domains[0])
	}
	if err := svc.EnforceExtraGates(result, opts); err == nil {
		t.Error("expected a regression against main")
	}
	opts.RatchetBranch = ""
	if err := svc.EnforceExtraGates(result, opts); err != nil {
		t.Errorf("expected improvement over the last entry: %v", err)
	}
	opts.RatchetBranch = "missing"
	if err := svc.EnforceExtraGates(result, opts); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Errorf("missing explicit baseline should identify the branch, got %v", err)
	}
}

func TestRatchetComparesOnlyTheDomainsAskedFor(t *testing.T) {
	store := &fakeHistoryStore{hist: domain.History{Entries: []domain.HistoryEntry{{
		Overall: 90,
		Domains: map[string]domain.DomainEntry{"core": {Percent: 60}, "other": {Percent: 95}},
	}}}}
	opts := CheckOptions{Ratchet: true, HistoryStore: store, Domains: []string{"core"}}
	kept := domain.Result{Passed: true, Domains: []domain.DomainResult{{Domain: "core", Covered: 6, Total: 10}}}
	if err := (&Service{}).EnforceExtraGates(kept, opts); err != nil {
		t.Fatalf("core kept its coverage and the other domain was not asked for: %v", err)
	}
	dropped := domain.Result{Passed: true, Domains: []domain.DomainResult{{Domain: "core", Covered: 5, Total: 10}}}
	if err := (&Service{}).EnforceExtraGates(dropped, opts); err == nil {
		t.Fatal("expected the drop in core")
	}
	opts.Domains = []string{"new"}
	added := domain.Result{Passed: true, Domains: []domain.DomainResult{{Domain: "new", Covered: 5, Total: 10}}}
	if err := (&Service{}).EnforceExtraGates(added, opts); err != nil {
		t.Fatalf("a new domain has nothing to regress from: %v", err)
	}
}
