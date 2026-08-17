// Package reconcile performs the three batch reconciliation checks over the
// parsed supplier submissions: capacity coverage, raw-material quota
// duplication and delivery-window timing. Results are deterministic and sorted
// so repeated runs with identical inputs produce identical output.
package reconcile

import (
	"sort"

	"github.com/oem-battery/capcheck/internal/config"
	"github.com/oem-battery/capcheck/internal/model"
)

// CapacityGap is a quarter where committed capacity is below demand.
type CapacityGap struct {
	Quarter  string `json:"quarter"`
	Demand   int64  `json:"demand"`
	Capacity int64  `json:"capacity"`
	Gap      int64  `json:"gap"`
}

// Result is the full reconciliation outcome.
type Result struct {
	CapacityGaps      []CapacityGap
	MaterialConflicts []MaterialConflict
	LateDeliveries    []LateDelivery
	Issues            []model.Issue
	SuppliersLoaded   int
	SkippedFiles      []string
	Quarters          []string
}

// Reconciler runs the three reconciliation checks against a configuration.
type Reconciler struct {
	cfg *config.Config
}

// New returns a Reconciler for the given configuration.
func New(cfg *config.Config) *Reconciler {
	return &Reconciler{cfg: cfg}
}

// Run performs the reconciliation over the given submissions and returns a
// fully sorted, deterministic result.
func (r *Reconciler) Run(subs []model.Submission) *Result {
	res := &Result{}

	capByQuarter, capIssues := capacityByQuarter(subs)
	res.Issues = append(res.Issues, capIssues...)

	demandByQuarter := r.cfg.DemandByQuarter()
	quarterSet := make(map[string]bool)
	for q := range demandByQuarter {
		quarterSet[q] = true
	}
	for q := range capByQuarter {
		quarterSet[q] = true
	}
	quarters := make([]string, 0, len(quarterSet))
	for q := range quarterSet {
		quarters = append(quarters, q)
	}
	sort.Strings(quarters)
	res.Quarters = quarters

	for _, q := range quarters {
		demand := demandByQuarter[q]
		cap := capByQuarter[q]
		if cap < demand {
			res.CapacityGaps = append(res.CapacityGaps, CapacityGap{Quarter: q, Demand: demand, Capacity: cap, Gap: demand - cap})
		}
	}

	conflicts, matIssues := checkQuotas(subs, r.cfg.MaterialQuotaLimits)
	res.MaterialConflicts = conflicts
	res.Issues = append(res.Issues, matIssues...)

	late, delIssues := checkDeliveries(subs, r.cfg)
	res.LateDeliveries = late
	res.Issues = append(res.Issues, delIssues...)

	res.SuppliersLoaded = countSuppliers(subs)
	sortResult(res)
	return res
}

func countSuppliers(subs []model.Submission) int {
	seen := make(map[string]bool)
	for _, s := range subs {
		seen[s.Supplier] = true
	}
	return len(seen)
}

func sortResult(r *Result) {
	sort.Slice(r.CapacityGaps, func(i, j int) bool { return r.CapacityGaps[i].Quarter < r.CapacityGaps[j].Quarter })
	sort.Slice(r.MaterialConflicts, func(i, j int) bool { return r.MaterialConflicts[i].Material < r.MaterialConflicts[j].Material })
	sort.Slice(r.LateDeliveries, func(i, j int) bool {
		if r.LateDeliveries[i].Supplier != r.LateDeliveries[j].Supplier {
			return r.LateDeliveries[i].Supplier < r.LateDeliveries[j].Supplier
		}
		if r.LateDeliveries[i].Quarter != r.LateDeliveries[j].Quarter {
			return r.LateDeliveries[i].Quarter < r.LateDeliveries[j].Quarter
		}
		return r.LateDeliveries[i].VehicleModel < r.LateDeliveries[j].VehicleModel
	})
	sort.SliceStable(r.Issues, func(i, j int) bool {
		if r.Issues[i].Type != r.Issues[j].Type {
			return r.Issues[i].Type < r.Issues[j].Type
		}
		if r.Issues[i].File != r.Issues[j].File {
			return r.Issues[i].File < r.Issues[j].File
		}
		if r.Issues[i].Line != r.Issues[j].Line {
			return r.Issues[i].Line < r.Issues[j].Line
		}
		return r.Issues[i].Detail < r.Issues[j].Detail
	})
	sort.Strings(r.Quarters)
}
