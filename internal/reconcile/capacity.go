package reconcile

import (
	"fmt"

	"github.com/oem-battery/capcheck/internal/model"
)

// capacityByQuarter deduplicates capacity per (supplier, quarter) -- since a
// supplier's quarterly capacity repeats across its material/delivery rows --
// and sums the deduplicated values per quarter. It reports an inconsistency
// when the same (supplier, quarter) reports differing capacity values.
func capacityByQuarter(subs []model.Submission) (map[string]int64, []model.Issue) {
	type key struct{ supplier, quarter string }
	first := make(map[key]int64)
	seen := make(map[key]bool)
	var issues []model.Issue
	for _, s := range subs {
		k := key{s.Supplier, s.Quarter}
		if !seen[k] {
			first[k] = s.Capacity
			seen[k] = true
			continue
		}
		if first[k] != s.Capacity {
			issues = append(issues, model.Issue{
				Type:     model.IssueInconsistentCapacity,
				Supplier: s.Supplier,
				File:     s.SourceFile,
				Line:     s.LineNumber,
				Detail:   fmt.Sprintf("supplier %s quarter %s capacity %d differs from earlier %d", s.Supplier, s.Quarter, s.Capacity, first[k]),
			})
		}
	}
	total := make(map[string]int64)
	for k, v := range first {
		total[k.quarter] += v
	}
	return total, issues
}
