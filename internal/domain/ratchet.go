package domain

import (
	"errors"
	"fmt"
)

// CheckRatchet compares like-named domains. New domains still have to
// meet policy, but have no previous measurement to regress from. When a
// recorded domain is gone, renamed or removed, nothing of its own is left to
// compare, so the overall coverage must not drop either. Older histories have
// just the overall percentage.
func (baseline HistoryEntry) CheckRatchet(result Result, tolerance float64) error {
	if result.ChangedOnly {
		if len(result.Domains) == 0 {
			return nil // no measured file changed
		}
		// Part of a domain says nothing about the whole one.
		baseline.Domains = nil
	}
	var regressions []error
	gone := len(baseline.Domains)
	for _, d := range result.Domains {
		prev, ok := baseline.Domains[d.Domain]
		if !ok {
			continue
		}
		gone--
		// Match the precision of old records so a rounded-up baseline
		// cannot report a regression when the counts haven't changed.
		before, now := prev.Percent, d.Stat().PercentRounded()
		if prev.Total > 0 {
			before = (CoverageStat{Covered: prev.Covered, Total: prev.Total}).Percent()
			now = d.Stat().Percent()
		}
		if coverageDropped(before, now, tolerance) {
			regressions = append(regressions, fmt.Errorf("ratchet: domain %q coverage decreased from %.12g%% to %.12g%% (tolerance %g points)", d.Domain, before, now, tolerance))
		}
	}
	if len(baseline.Domains) == 0 || gone > 0 {
		if current := result.OverallPercent(); coverageDropped(baseline.Overall, current, tolerance) {
			regressions = append(regressions, fmt.Errorf("coverage decreased from %.1f%% to %.1f%% (--ratchet prevents regression)", baseline.Overall, current))
		}
	}
	return errors.Join(regressions...)
}

func coverageDropped(before, now, tolerance float64) bool {
	if tolerance == 0 {
		return now < before
	}
	// Allow for floating-point error at an inclusive decimal boundary.
	return before-now > tolerance+1e-12
}
