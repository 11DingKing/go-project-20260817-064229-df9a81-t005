package reconcile

import (
	"fmt"

	"github.com/oem-battery/capcheck/internal/model"
)

// MaterialConflict is an over-allocation of a raw material: the total quota
// claimed across suppliers exceeds the configured limit.
type MaterialConflict struct {
	Material  string `json:"material"`
	Allocated int64  `json:"allocated"`
	Limit     int64  `json:"limit"`
	Over      int64  `json:"over"`
}

// checkQuotas sums each material's claimed quota across all suppliers and
// reports conflicts where the total exceeds the configured limit. It also
// reports a supplier declaring the same material more than once for the same
// quarter and materials that have no configured limit.
func checkQuotas(subs []model.Submission, limits map[string]int64) ([]MaterialConflict, []model.Issue) {
	allocated := make(map[string]int64)
	// A supplier depending on the same material in different quarters is
	// expected; declaring it twice for the same quarter is a data error.
	type smqKey struct{ supplier, quarter, material string }
	seenSMQ := make(map[smqKey]bool)
	warnedMaterial := make(map[string]bool)
	var issues []model.Issue
	for _, s := range subs {
		if !s.HasMaterial {
			continue
		}
		allocated[s.Material] += s.MaterialQuota
		k := smqKey{s.Supplier, s.Quarter, s.Material}
		if seenSMQ[k] {
			issues = append(issues, model.Issue{
				Type:     model.IssueDuplicateMaterial,
				Supplier: s.Supplier,
				File:     s.SourceFile,
				Line:     s.LineNumber,
				Detail:   fmt.Sprintf("supplier %s declares material %q more than once for quarter %s", s.Supplier, s.Material, s.Quarter),
			})
		}
		seenSMQ[k] = true
		if _, ok := limits[s.Material]; !ok && !warnedMaterial[s.Material] {
			warnedMaterial[s.Material] = true
			issues = append(issues, model.Issue{
				Type:   model.IssueUnconfiguredMaterial,
				File:   s.SourceFile,
				Line:   s.LineNumber,
				Detail: fmt.Sprintf("material %q has no configured quota limit", s.Material),
			})
		}
	}
	var conflicts []MaterialConflict
	for mat, total := range allocated {
		limit, ok := limits[mat]
		if !ok {
			continue
		}
		if total > limit {
			conflicts = append(conflicts, MaterialConflict{Material: mat, Allocated: total, Limit: limit, Over: total - limit})
		}
	}
	return conflicts, issues
}
