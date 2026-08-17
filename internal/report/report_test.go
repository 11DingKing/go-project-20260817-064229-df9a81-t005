package report_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/oem-battery/capcheck/internal/model"
	"github.com/oem-battery/capcheck/internal/reconcile"
	"github.com/oem-battery/capcheck/internal/report"
)

func sampleResult() *reconcile.Result {
	return &reconcile.Result{
		CapacityGaps: []reconcile.CapacityGap{
			{Quarter: "2026Q1", Demand: 10000, Capacity: 8000, Gap: 2000},
		},
		MaterialConflicts: []reconcile.MaterialConflict{
			{Material: "lithium", Allocated: 9000, Limit: 8000, Over: 1000},
		},
		LateDeliveries: []reconcile.LateDelivery{
			{Supplier: "CATL", Quarter: "2026Q1", VehicleModel: "ModelA",
				WindowEnd:       time.Date(2026, 1, 30, 0, 0, 0, 0, time.UTC),
				ProductionStart: time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC),
				ToleranceDays:   7, LateDays: 8},
		},
		Issues: []model.Issue{
			{Type: model.IssueDuplicateLine, File: "a.csv", Line: 5, Detail: "duplicate row"},
		},
		SuppliersLoaded: 2,
		SkippedFiles:    []string{"b.csv (not found)"},
		Quarters:        []string{"2026Q1"},
	}
}

func TestExitCodePrecedence(t *testing.T) {
	if code := report.ExitCode(&reconcile.Result{}, nil); code != 0 {
		t.Errorf("clean result = %d, want 0", code)
	}
	gap := &reconcile.Result{CapacityGaps: []reconcile.CapacityGap{{Quarter: "2026Q1"}}}
	if code := report.ExitCode(gap, nil); code != 1 {
		t.Errorf("gap result = %d, want 1", code)
	}
	conflict := &reconcile.Result{MaterialConflicts: []reconcile.MaterialConflict{{Material: "x"}}}
	if code := report.ExitCode(conflict, nil); code != 2 {
		t.Errorf("conflict result = %d, want 2", code)
	}
	late := &reconcile.Result{LateDeliveries: []reconcile.LateDelivery{{Supplier: "x"}}}
	if code := report.ExitCode(late, nil); code != 2 {
		t.Errorf("late result = %d, want 2", code)
	}
	if code := report.ExitCode(&reconcile.Result{}, os.ErrInvalid); code != 3 {
		t.Errorf("input error = %d, want 3", code)
	}
	// Gap takes precedence over conflict.
	both := &reconcile.Result{
		CapacityGaps:      []reconcile.CapacityGap{{Quarter: "2026Q1"}},
		MaterialConflicts: []reconcile.MaterialConflict{{Material: "x"}},
	}
	if code := report.ExitCode(both, nil); code != 1 {
		t.Errorf("gap+conflict = %d, want 1 (gap precedence)", code)
	}
}

func TestWriteJSONDeterministic(t *testing.T) {
	dir := t.TempDir()
	p1 := filepath.Join(dir, "r1.json")
	p2 := filepath.Join(dir, "r2.json")
	r := sampleResult()
	code := report.ExitCode(r, nil)
	if err := report.WriteJSON(p1, r, code); err != nil {
		t.Fatalf("write1: %v", err)
	}
	if err := report.WriteJSON(p2, r, code); err != nil {
		t.Fatalf("write2: %v", err)
	}
	b1, _ := os.ReadFile(p1)
	b2, _ := os.ReadFile(p2)
	if !bytes.Equal(b1, b2) {
		t.Fatal("JSON report is not deterministic across runs")
	}
	if !strings.Contains(string(b1), "\"exit_code\": 1") {
		t.Errorf("report should contain exit_code 1, got:\n%s", b1)
	}
	if !strings.Contains(string(b1), "lithium") {
		t.Errorf("report should mention lithium conflict")
	}
}

func TestWriteJSONNilSlicesNotNull(t *testing.T) {
	p := filepath.Join(t.TempDir(), "r.json")
	r := &reconcile.Result{} // all nil slices
	if err := report.WriteJSON(p, r, 0); err != nil {
		t.Fatalf("write: %v", err)
	}
	b, _ := os.ReadFile(p)
	if strings.Contains(string(b), "null") {
		t.Errorf("nil slices should serialize as [], not null:\n%s", b)
	}
}

func TestPrintSummary(t *testing.T) {
	r := sampleResult()
	var buf bytes.Buffer
	report.PrintSummary(&buf, r, 1)
	out := buf.String()
	for _, want := range []string{"Capacity Reconciliation Summary", "2026Q1: demand 10000", "lithium: allocated 9000", "CATL 2026Q1 ModelA", "Exit code: 1"} {
		if !strings.Contains(out, want) {
			t.Errorf("summary missing %q, got:\n%s", want, out)
		}
	}
}
