package reconcile

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/oem-battery/capcheck/internal/config"
	"github.com/oem-battery/capcheck/internal/model"
)

func loadTestConfig(t *testing.T, json string) *config.Config {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(json), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	return cfg
}

const baseConfig = `{
  "supplier_files": ["a.csv"],
  "demand_forecast": [
    {"quarter": "2026Q1", "vehicle_model": "ModelA", "demand": 10000, "production_start": "2026-01-15"},
    {"quarter": "2026Q2", "vehicle_model": "ModelA", "demand": 12000, "production_start": "2026-04-10"}
  ],
  "material_quota_limits": {"lithium": 8000, "cobalt": 3000},
  "delivery_tolerance_days": 7
}`

func mustSub(raw, q string, cap int64, mat string, quota int64, we string, model2 string) model.Submission {
	s := model.Submission{RawSupplier: raw, Supplier: raw, Quarter: q, Capacity: cap, SourceFile: "a.csv", LineNumber: 2}
	if mat != "" {
		s.Material = mat
		s.MaterialQuota = quota
		s.HasMaterial = true
	}
	if we != "" {
		t, _ := time.Parse("2006-01-02", we)
		s.WindowEnd = t
		s.HasWindow = true
	}
	if model2 != "" {
		s.VehicleModel = model2
	}
	return s
}

func TestCapacityGapDetected(t *testing.T) {
	cfg := loadTestConfig(t, baseConfig)
	subs := []model.Submission{
		mustSub("CATL", "2026Q1", 4000, "lithium", 2000, "2026-01-10", "ModelA"),
		mustSub("BYD", "2026Q1", 5000, "cobalt", 500, "2026-01-12", "ModelA"),
		mustSub("CATL", "2026Q2", 12000, "lithium", 2000, "2026-03-25", "ModelA"),
	}
	res := New(cfg).Run(subs)
	if len(res.CapacityGaps) != 1 {
		t.Fatalf("expected 1 capacity gap, got %d: %+v", len(res.CapacityGaps), res.CapacityGaps)
	}
	g := res.CapacityGaps[0]
	if g.Quarter != "2026Q1" || g.Gap != 1000 {
		t.Errorf("gap = %+v, want 2026Q1 gap 1000", g)
	}
}

func TestCapacityNoGapWhenCovered(t *testing.T) {
	cfg := loadTestConfig(t, baseConfig)
	subs := []model.Submission{
		mustSub("CATL", "2026Q1", 10000, "lithium", 2000, "2026-01-10", "ModelA"),
		mustSub("CATL", "2026Q2", 12000, "lithium", 2000, "2026-03-25", "ModelA"),
	}
	res := New(cfg).Run(subs)
	if len(res.CapacityGaps) != 0 {
		t.Fatalf("expected no capacity gap, got %d", len(res.CapacityGaps))
	}
}

func TestCapacityInconsistentCapacity(t *testing.T) {
	cfg := loadTestConfig(t, baseConfig)
	// Same supplier/quarter, two different capacity values across rows.
	subs := []model.Submission{
		mustSub("CATL", "2026Q1", 5000, "lithium", 2000, "2026-01-10", "ModelA"),
		mustSub("CATL", "2026Q1", 6000, "cobalt", 500, "2026-01-10", "ModelA"),
	}
	res := New(cfg).Run(subs)
	found := false
	for _, iss := range res.Issues {
		if iss.Type == model.IssueInconsistentCapacity {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected inconsistent_capacity issue, got %v", res.Issues)
	}
}

func TestQuotaConflictDetected(t *testing.T) {
	cfg := loadTestConfig(t, baseConfig)
	subs := []model.Submission{
		mustSub("CATL", "2026Q1", 10000, "lithium", 5000, "2026-01-10", "ModelA"),
		mustSub("BYD", "2026Q1", 0, "lithium", 4000, "2026-01-12", "ModelA"),
	}
	res := New(cfg).Run(subs)
	if len(res.MaterialConflicts) != 1 {
		t.Fatalf("expected 1 material conflict, got %d: %+v", len(res.MaterialConflicts), res.MaterialConflicts)
	}
	c := res.MaterialConflicts[0]
	if c.Material != "lithium" || c.Over != 1000 {
		t.Errorf("conflict = %+v, want lithium over 1000", c)
	}
}

func TestQuotaNoConflictAtLimit(t *testing.T) {
	cfg := loadTestConfig(t, baseConfig)
	subs := []model.Submission{
		mustSub("CATL", "2026Q1", 10000, "lithium", 8000, "2026-01-10", "ModelA"),
	}
	res := New(cfg).Run(subs)
	if len(res.MaterialConflicts) != 0 {
		t.Fatalf("expected no conflict at exactly the limit, got %v", res.MaterialConflicts)
	}
}

func TestQuotaDuplicateMaterialWithinSupplier(t *testing.T) {
	cfg := loadTestConfig(t, baseConfig)
	subs := []model.Submission{
		mustSub("CATL", "2026Q1", 10000, "lithium", 3000, "2026-01-10", "ModelA"),
		mustSub("CATL", "2026Q1", 10000, "lithium", 3000, "2026-01-10", "ModelA"),
	}
	res := New(cfg).Run(subs)
	found := false
	for _, iss := range res.Issues {
		if iss.Type == model.IssueDuplicateMaterial {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected duplicate_material_allocation issue, got %v", res.Issues)
	}
}

func TestDeliveryLateDetected(t *testing.T) {
	cfg := loadTestConfig(t, baseConfig)
	// Production start 2026-01-15, tolerance 7 -> deadline 2026-01-22.
	// Window end 2026-01-30 is after the deadline.
	subs := []model.Submission{
		mustSub("CATL", "2026Q1", 10000, "lithium", 2000, "2026-01-30", "ModelA"),
	}
	res := New(cfg).Run(subs)
	if len(res.LateDeliveries) != 1 {
		t.Fatalf("expected 1 late delivery, got %d: %+v", len(res.LateDeliveries), res.LateDeliveries)
	}
	d := res.LateDeliveries[0]
	if d.VehicleModel != "ModelA" || d.LateDays != 8 {
		t.Errorf("late = %+v, want ModelA late 8 days", d)
	}
}

func TestDeliveryOnTimeNoLate(t *testing.T) {
	cfg := loadTestConfig(t, baseConfig)
	// Window end 2026-01-22 equals the deadline exactly: not late.
	subs := []model.Submission{
		mustSub("CATL", "2026Q1", 10000, "lithium", 2000, "2026-01-22", "ModelA"),
	}
	res := New(cfg).Run(subs)
	if len(res.LateDeliveries) != 0 {
		t.Fatalf("expected no late delivery at deadline, got %v", res.LateDeliveries)
	}
}

func TestDeliveryUnknownModelIssue(t *testing.T) {
	cfg := loadTestConfig(t, baseConfig)
	subs := []model.Submission{
		mustSub("CATL", "2026Q1", 10000, "lithium", 2000, "2026-01-30", "ModelZ"),
	}
	res := New(cfg).Run(subs)
	found := false
	for _, iss := range res.Issues {
		if iss.Type == model.IssueUnmatchedModel {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected unmatched_model issue, got %v", res.Issues)
	}
	if len(res.LateDeliveries) != 0 {
		t.Errorf("unknown model should not produce a late delivery")
	}
}

func TestRunIdempotentAndSorted(t *testing.T) {
	cfg := loadTestConfig(t, baseConfig)
	subs := []model.Submission{
		mustSub("BYD", "2026Q1", 4000, "lithium", 5000, "2026-01-30", "ModelA"),
		mustSub("CATL", "2026Q1", 4000, "lithium", 4000, "2026-01-29", "ModelA"),
	}
	r1 := New(cfg).Run(subs)
	r2 := New(cfg).Run(subs)
	if len(r1.CapacityGaps) != len(r2.CapacityGaps) || len(r1.MaterialConflicts) != len(r2.MaterialConflicts) {
		t.Fatal("run not idempotent")
	}
	if len(r1.CapacityGaps) > 0 && r1.CapacityGaps[0].Quarter != "2026Q1" {
		t.Errorf("gaps not sorted: %+v", r1.CapacityGaps)
	}
	if len(r1.MaterialConflicts) > 0 && r1.MaterialConflicts[0].Material != "lithium" {
		t.Errorf("conflicts not sorted: %+v", r1.MaterialConflicts)
	}
	if len(r1.LateDeliveries) == 2 && r1.LateDeliveries[0].Supplier != "BYD" {
		t.Errorf("late deliveries not sorted by supplier: %+v", r1.LateDeliveries)
	}
}
