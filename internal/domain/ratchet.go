package domain

import (
	"errors"
	"fmt"
)

// CheckRatchet compares like-named domains. New domains still have to
// meet policy, but have no previous measurement to regress from.
func (baseline HistoryEntry) CheckRatchet(result Result, tolerance float64) error {
	if len(baseline.Domains) == 0 {
		// Older histories can have just the overall percentage.
		if current := result.OverallPercent(); coverageDropped(baseline.Overall, current, tolerance) {
			return fmt.Errorf("coverage decreased from %.1f%% to %.1f%% (--ratchet prevents regression)", baseline.Overall, current)
		}
		return nil
	}
	var regressions []error
	for _, d := range result.Domains {
		prev, ok := baseline.Domains[d.Domain]
		if !ok {
			continue
		}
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
	return errors.Join(regressions...)
}

func coverageDropped(before, now, tolerance float64) bool {
	if tolerance == 0 {
		return now < before
	}
	// Allow for floating-point error at an inclusive decimal boundary.
	return before-now > tolerance+1e-12
}
