package domain

import "testing"

// An entry recorded without line counts is compared by its percentage.
func TestCheckRatchetComparesAnEntryWithoutCounts(t *testing.T) {
	base := HistoryEntry{Domains: map[string]DomainEntry{"core": {Percent: 80}}}
	now := Result{Domains: []DomainResult{{Domain: "core", Covered: 50, Total: 100}}}
	if err := base.CheckRatchet(now, 0); err == nil {
		t.Fatal("a drop from 80 to 50 percent passed")
	}
}
