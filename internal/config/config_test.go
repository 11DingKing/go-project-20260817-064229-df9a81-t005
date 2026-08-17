package config_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/oem-battery/capcheck/internal/config"
)

func writeConfigFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}

const validConfig = `{
  "supplier_files": ["suppliers/a.csv", "suppliers/b.csv"],
  "demand_forecast": [
    {"quarter": "2026Q1", "vehicle_model": "ModelA", "demand": 10000, "production_start": "2026-01-15"},
    {"quarter": "2026Q2", "vehicle_model": "ModelA", "demand": 12000, "production_start": "2026-04-10"},
    {"quarter": "2026Q2", "vehicle_model": "ModelB", "demand": 8000, "production_start": "2026-06-01"}
  ],
  "material_quota_limits": {"lithium": 8000, "cobalt": 3000},
  "delivery_tolerance_days": 7,
  "supplier_aliases": {"CATL": ["CATL Ltd"]}
}`

func TestLoadValidConfig(t *testing.T) {
	path := writeConfigFile(t, "config.json", validConfig)
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	demand := cfg.DemandByQuarter()
	if demand["2026Q1"] != 10000 {
		t.Errorf("Q1 demand = %d, want 10000", demand["2026Q1"])
	}
	if demand["2026Q2"] != 20000 {
		t.Errorf("Q2 demand = %d, want 20000", demand["2026Q2"])
	}
	ps, ok := cfg.ProductionStart("2026Q1", "ModelA")
	if !ok {
		t.Fatal("production start for Q1/ModelA not found")
	}
	if want := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC); !ps.Equal(want) {
		t.Errorf("production start = %v, want %v", ps, want)
	}
	quarters := cfg.Quarters()
	if len(quarters) != 2 || quarters[0] != "2026Q1" || quarters[1] != "2026Q2" {
		t.Errorf("quarters = %v, want [2026Q1 2026Q2]", quarters)
	}
}

func TestLoadMissingFile(t *testing.T) {
	_, err := config.Load(filepath.Join(t.TempDir(), "missing.json"))
	if err == nil {
		t.Fatal("expected error for missing config, got nil")
	}
}

func TestLoadInvalidJSON(t *testing.T) {
	path := writeConfigFile(t, "config.json", "{not valid json")
	if _, err := config.Load(path); err == nil {
		t.Fatal("expected error for invalid JSON, got nil")
	}
}

func TestLoadEmptyDemandRejected(t *testing.T) {
	path := writeConfigFile(t, "config.json", `{"supplier_files":["a.csv"],"demand_forecast":[]}`)
	if _, err := config.Load(path); err == nil {
		t.Fatal("expected error for empty demand_forecast")
	}
}

func TestLoadNoSupplierFilesRejected(t *testing.T) {
	path := writeConfigFile(t, "config.json", `{"supplier_files":[],"demand_forecast":[{"quarter":"2026Q1","vehicle_model":"M","demand":1,"production_start":"2026-01-01"}]}`)
	if _, err := config.Load(path); err == nil {
		t.Fatal("expected error for empty supplier_files")
	}
}

func TestLoadNegativeDemandRejected(t *testing.T) {
	path := writeConfigFile(t, "config.json", `{"supplier_files":["a.csv"],"demand_forecast":[{"quarter":"2026Q1","vehicle_model":"M","demand":-5,"production_start":"2026-01-01"}]}`)
	if _, err := config.Load(path); err == nil {
		t.Fatal("expected error for negative demand")
	}
}

func TestLoadDuplicateDemandRejected(t *testing.T) {
	path := writeConfigFile(t, "config.json", `{"supplier_files":["a.csv"],"demand_forecast":[
		{"quarter":"2026Q1","vehicle_model":"M","demand":1,"production_start":"2026-01-01"},
		{"quarter":"2026Q1","vehicle_model":"M","demand":2,"production_start":"2026-01-01"}]}`)
	if _, err := config.Load(path); err == nil {
		t.Fatal("expected error for duplicate demand entry")
	}
}

func TestLoadAliasConflictRejected(t *testing.T) {
	path := writeConfigFile(t, "config.json", `{"supplier_files":["a.csv"],"demand_forecast":[{"quarter":"2026Q1","vehicle_model":"M","demand":1,"production_start":"2026-01-01"}],"supplier_aliases":{"CATL":["BYD"],"BYD":["BYD Co"]}}`)
	if _, err := config.Load(path); err == nil {
		t.Fatal("expected error for alias declared under multiple canonical names")
	}
}

func TestResolvedSupplierFilesRelative(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(validConfig), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	resolved := cfg.ResolvedSupplierFiles()
	want := filepath.Join(dir, "suppliers", "a.csv")
	if resolved[0] != want {
		t.Errorf("resolved[0] = %q, want %q", resolved[0], want)
	}
}

func TestLoadLowercaseQuarterNormalized(t *testing.T) {
	path := writeConfigFile(t, "config.json", `{"supplier_files":["a.csv"],"demand_forecast":[{"quarter":"2026q1","vehicle_model":"M","demand":1,"production_start":"2026-01-01"}]}`)
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("lowercase quarter should be normalized: %v", err)
	}
	if cfg.DemandByQuarter()["2026Q1"] != 1 {
		t.Errorf("expected normalized 2026Q1 demand")
	}
}
