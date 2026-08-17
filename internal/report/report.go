// Package report renders the reconciliation result as a deterministic JSON
// document and a human-readable summary on standard output.
package report

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"github.com/oem-battery/capcheck/internal/model"
	"github.com/oem-battery/capcheck/internal/reconcile"
)

type summaryJSON struct {
	SuppliersLoaded   int `json:"suppliers_loaded"`
	SuppliersSkipped  int `json:"suppliers_skipped"`
	QuartersChecked   int `json:"quarters_checked"`
	CapacityGaps      int `json:"capacity_gaps"`
	MaterialConflicts int `json:"material_conflicts"`
	LateDeliveries    int `json:"late_deliveries"`
	DataQualityIssues int `json:"data_quality_issues"`
}

type reportJSON struct {
	Summary           summaryJSON                  `json:"summary"`
	CapacityGaps      []reconcile.CapacityGap      `json:"capacity_gaps"`
	MaterialConflicts []reconcile.MaterialConflict `json:"material_conflicts"`
	LateDeliveries    []reconcile.LateDelivery     `json:"late_deliveries"`
	SkippedFiles      []string                     `json:"skipped_files"`
	DataQualityIssues []model.Issue                `json:"data_quality_issues"`
	ExitCode          int                          `json:"exit_code"`
}

// WriteJSON writes the deterministic JSON report to path.
func WriteJSON(path string, r *reconcile.Result, exitCode int) error {
	skipped := append([]string(nil), r.SkippedFiles...)
	sort.Strings(skipped)
	doc := reportJSON{
		Summary: summaryJSON{
			SuppliersLoaded:   r.SuppliersLoaded,
			SuppliersSkipped:  len(r.SkippedFiles),
			QuartersChecked:   len(r.Quarters),
			CapacityGaps:      len(r.CapacityGaps),
			MaterialConflicts: len(r.MaterialConflicts),
			LateDeliveries:    len(r.LateDeliveries),
			DataQualityIssues: len(r.Issues),
		},
		CapacityGaps:      orEmptyGaps(r.CapacityGaps),
		MaterialConflicts: orEmptyConflicts(r.MaterialConflicts),
		LateDeliveries:    orEmptyLate(r.LateDeliveries),
		SkippedFiles:      orEmptyStrings(skipped),
		DataQualityIssues: orEmptyIssues(r.Issues),
		ExitCode:          exitCode,
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}

func orEmptyGaps(g []reconcile.CapacityGap) []reconcile.CapacityGap {
	if g == nil {
		return []reconcile.CapacityGap{}
	}
	return g
}
func orEmptyConflicts(c []reconcile.MaterialConflict) []reconcile.MaterialConflict {
	if c == nil {
		return []reconcile.MaterialConflict{}
	}
	return c
}
func orEmptyLate(l []reconcile.LateDelivery) []reconcile.LateDelivery {
	if l == nil {
		return []reconcile.LateDelivery{}
	}
	return l
}
func orEmptyStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
func orEmptyIssues(i []model.Issue) []model.Issue {
	if i == nil {
		return []model.Issue{}
	}
	return i
}

// PrintSummary writes a human-readable summary to w.
func PrintSummary(w io.Writer, r *reconcile.Result, exitCode int) {
	fmt.Fprintln(w, "Capacity Reconciliation Summary")
	fmt.Fprintln(w, "================================")
	fmt.Fprintf(w, "Suppliers loaded: %d (skipped: %d)\n", r.SuppliersLoaded, len(r.SkippedFiles))
	fmt.Fprintf(w, "Quarters checked: %s\n", joinQuarters(r.Quarters))
	fmt.Fprintf(w, "Data quality issues: %d\n", len(r.Issues))

	fmt.Fprintf(w, "\nCapacity gaps (%d):\n", len(r.CapacityGaps))
	if len(r.CapacityGaps) == 0 {
		fmt.Fprintln(w, "  none")
	}
	for _, g := range r.CapacityGaps {
		fmt.Fprintf(w, "  - %s: demand %d, capacity %d, gap %d\n", g.Quarter, g.Demand, g.Capacity, g.Gap)
	}

	fmt.Fprintf(w, "\nMaterial conflicts (%d):\n", len(r.MaterialConflicts))
	if len(r.MaterialConflicts) == 0 {
		fmt.Fprintln(w, "  none")
	}
	for _, c := range r.MaterialConflicts {
		fmt.Fprintf(w, "  - %s: allocated %d, limit %d, over %d\n", c.Material, c.Allocated, c.Limit, c.Over)
	}

	fmt.Fprintf(w, "\nLate deliveries (%d):\n", len(r.LateDeliveries))
	if len(r.LateDeliveries) == 0 {
		fmt.Fprintln(w, "  none")
	}
	for _, d := range r.LateDeliveries {
		fmt.Fprintf(w, "  - %s %s %s: window_end %s, production_start %s, late %dd (tolerance %dd)\n",
			d.Supplier, d.Quarter, d.VehicleModel,
			d.WindowEnd.Format("2006-01-02"), d.ProductionStart.Format("2006-01-02"),
			d.LateDays, d.ToleranceDays)
	}

	if len(r.Issues) > 0 {
		fmt.Fprintf(w, "\nData quality issues (%d):\n", len(r.Issues))
		for _, iss := range r.Issues {
			fmt.Fprintf(w, "  - %s\n", formatIssue(iss))
		}
	}
	if len(r.SkippedFiles) > 0 {
		fmt.Fprintf(w, "\nSkipped files (%d):\n", len(r.SkippedFiles))
		for _, s := range r.SkippedFiles {
			fmt.Fprintf(w, "  - %s\n", s)
		}
	}
	fmt.Fprintf(w, "\nExit code: %d (%s)\n", exitCode, ExitReason(exitCode))
}

// FormatIssue returns a single-line, human-readable description of an issue.
// Exported so the CLI can reuse it for the validate subcommand.
func FormatIssue(iss model.Issue) string {
	return formatIssue(iss)
}

func formatIssue(iss model.Issue) string {
	loc := iss.File
	if iss.Line > 0 {
		loc = fmt.Sprintf("%s:%d", iss.File, iss.Line)
	}
	if loc == "" {
		return fmt.Sprintf("[%s] %s", iss.Type, iss.Detail)
	}
	return fmt.Sprintf("[%s] %s: %s", iss.Type, loc, iss.Detail)
}

func joinQuarters(qs []string) string {
	if len(qs) == 0 {
		return "none"
	}
	return strings.Join(qs, ", ")
}
