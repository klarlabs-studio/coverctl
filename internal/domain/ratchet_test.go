package domain

import "testing"

func TestCheckRatchet(t *testing.T) {
	base := HistoryEntry{
		Overall: 80,
		Domains: map[string]DomainEntry{"core": {Covered: 800, Total: 1000, Percent: 80}},
	}
	for _, tc := range []struct {
		name      string
		covered   int
		tolerance float64
		wantDrop  bool
	}{
		{"strict", 799, 0, true},
		{"within tolerance", 799, 0.2, false},
		{"at tolerance", 798, 0.2, false},
		{"beyond tolerance", 797, 0.2, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := Result{Domains: []DomainResult{
				{Domain: "core", Covered: tc.covered, Total: 1000},
				{Domain: "new", Covered: 10, Total: 1000},
			}}
			if err := base.CheckRatchet(result, tc.tolerance); (err != nil) != tc.wantDrop {
				t.Fatalf("CheckRatchet error = %v, want drop %t", err, tc.wantDrop)
			}
		})
	}
}

func TestCheckRatchetLegacyRounding(t *testing.T) {
	base := HistoryEntry{Domains: map[string]DomainEntry{"core": {Percent: 66.7}}}
	result := Result{Domains: []DomainResult{{Domain: "core", Covered: 2, Total: 3}}}
	if err := base.CheckRatchet(result, 0); err != nil {
		t.Fatalf("unchanged coverage compared with a rounded baseline: %v", err)
	}
}

func TestCheckRatchetFallsBackToOverallWhenARecordedDomainIsGone(t *testing.T) {
	base := HistoryEntry{Overall: 80, Domains: map[string]DomainEntry{
		"core": {Covered: 90, Total: 100, Percent: 90},
		"api":  {Covered: 70, Total: 100, Percent: 70},
	}}
	for _, tc := range []struct {
		name     string
		domains  []DomainResult
		wantDrop bool
	}{
		{"all renamed, coverage collapsed", []DomainResult{{Domain: "a", Covered: 10, Total: 200}}, true},
		{"all renamed, coverage kept", []DomainResult{{Domain: "a", Covered: 160, Total: 200}}, false},
		{"one renamed, coverage dropped", []DomainResult{{Domain: "core", Covered: 90, Total: 100}, {Domain: "web", Covered: 10, Total: 100}}, true},
		{"none gone, overall is not compared", []DomainResult{
			{Domain: "core", Covered: 90, Total: 100}, {Domain: "api", Covered: 70, Total: 100}, {Domain: "new", Covered: 0, Total: 100},
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := base.CheckRatchet(Result{Domains: tc.domains}, 0); (err != nil) != tc.wantDrop {
				t.Fatalf("CheckRatchet error = %v, want drop %t", err, tc.wantDrop)
			}
		})
	}
}

func TestCheckRatchetOfChangedFilesComparesOnlyTheOverall(t *testing.T) {
	base := HistoryEntry{Overall: 50, Domains: map[string]DomainEntry{"core": {Covered: 90, Total: 100, Percent: 90}}}
	changed := Result{ChangedOnly: true, Domains: []DomainResult{{Domain: "core", Covered: 6, Total: 10}}}
	if err := base.CheckRatchet(changed, 0); err != nil {
		t.Fatalf("one changed file was compared with its whole domain: %v", err)
	}
	changed.Domains[0].Covered = 4
	if err := base.CheckRatchet(changed, 0); err == nil {
		t.Fatal("expected the drop below the overall coverage")
	}
	// Only tests changed: nothing was measured, so nothing may pass as kept.
	if err := base.CheckRatchet(Result{ChangedOnly: true}, 0); err == nil {
		t.Fatal("expected a failure when nothing was measured")
	}
}
