package input

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/oem-battery/capcheck/internal/model"
)

const csvHeader = "supplier,quarter,committed_capacity,delivery_lead_days,region,material,material_quota,delivery_window_start,delivery_window_end,vehicle_model\n"

func writeFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	return path
}

func mustAlias(t *testing.T) *model.AliasMap {
	t.Helper()
	am, err := model.NewAliasMap(map[string][]string{"CATL": {"CATL Ltd"}})
	if err != nil {
		t.Fatalf("alias: %v", err)
	}
	return am
}

func TestParseFileValid(t *testing.T) {
	am := mustAlias(t)
	content := csvHeader +
		"CATL,2026Q1,5000,30,Anhui,lithium,2000,2025-12-01,2026-01-10,ModelA\n" +
		"CATL Ltd,2026Q1,5000,30,Anhui,cobalt,500,2025-12-01,2026-01-10,ModelA\n"
	subs, issues, skipped, reason := parseFile("a.csv", []byte(content), am)
	if skipped {
		t.Fatalf("file should not be skipped: %s", reason)
	}
	if len(issues) != 0 {
		t.Fatalf("expected no issues, got %d: %v", len(issues), issues)
	}
	if len(subs) != 2 {
		t.Fatalf("expected 2 submissions, got %d", len(subs))
	}
	if subs[0].Supplier != "CATL" {
		t.Errorf("first supplier = %q, want CATL", subs[0].Supplier)
	}
	if subs[1].Supplier != "CATL" {
		t.Errorf("alias-resolved supplier = %q, want CATL", subs[1].Supplier)
	}
	if !subs[0].HasMaterial || subs[0].Material != "lithium" {
		t.Errorf("material not parsed: %+v", subs[0])
	}
	if !subs[0].HasWindow {
		t.Errorf("window not parsed: %+v", subs[0])
	}
}

func TestParseFileDuplicateLine(t *testing.T) {
	am := mustAlias(t)
	row := "CATL,2026Q1,5000,30,Anhui,lithium,2000,2025-12-01,2026-01-10,ModelA\n"
	content := csvHeader + row + row
	subs, issues, _, _ := parseFile("a.csv", []byte(content), am)
	if len(subs) != 1 {
		t.Fatalf("expected 1 submission after dedup, got %d", len(subs))
	}
	var dup model.Issue
	found := false
	for _, iss := range issues {
		if iss.Type == model.IssueDuplicateLine {
			dup = iss
			found = true
		}
	}
	if !found {
		t.Fatalf("expected duplicate_line issue, got %v", issues)
	}
	if dup.Line != 3 {
		t.Errorf("duplicate line = %d, want 3", dup.Line)
	}
}

func TestParseFileNegativeCapacity(t *testing.T) {
	am := mustAlias(t)
	content := csvHeader + "CATL,2026Q1,-5,30,Anhui,lithium,2000,2025-12-01,2026-01-10,ModelA\n"
	subs, issues, _, _ := parseFile("a.csv", []byte(content), am)
	if len(subs) != 0 {
		t.Fatalf("expected 0 submissions for negative capacity, got %d", len(subs))
	}
	found := false
	for _, iss := range issues {
		if iss.Type == model.IssueNegativeCapacity {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected negative_capacity issue, got %v", issues)
	}
}

func TestParseFileEmptyFile(t *testing.T) {
	am := mustAlias(t)
	subs, issues, skipped, _ := parseFile("a.csv", nil, am)
	if skipped {
		t.Fatal("empty file should not be hard-skipped")
	}
	if len(subs) != 0 {
		t.Fatalf("expected 0 submissions, got %d", len(subs))
	}
	if len(issues) != 1 || issues[0].Type != model.IssueEmptyFile {
		t.Fatalf("expected empty_file issue, got %v", issues)
	}
}

func TestParseFileMalformedHeader(t *testing.T) {
	am := mustAlias(t)
	content := "a,b,c\nCATL,2026Q1,5000\n"
	subs, _, skipped, reason := parseFile("a.csv", []byte(content), am)
	if !skipped {
		t.Fatal("expected file skipped for bad header")
	}
	if reason == "" {
		t.Error("expected non-empty skip reason")
	}
	if len(subs) != 0 {
		t.Fatalf("expected 0 submissions, got %d", len(subs))
	}
}

func TestParseFileMalformedRow(t *testing.T) {
	am := mustAlias(t)
	content := csvHeader +
		"CATL,2026Q1,notanumber,30,Anhui,lithium,2000,2025-12-01,2026-01-10,ModelA\n" +
		"CATL,2026Q1,5000,30,Anhui,lithium,2000,bad-date,2026-01-10,ModelA\n"
	subs, issues, _, _ := parseFile("a.csv", []byte(content), am)
	if len(subs) != 0 {
		t.Fatalf("expected 0 valid submissions, got %d", len(subs))
	}
	count := 0
	for _, iss := range issues {
		if iss.Type == model.IssueMalformedRow {
			count++
		}
	}
	if count != 2 {
		t.Errorf("expected 2 malformed_row issues, got %d", count)
	}
}

func TestParseRowDeliveryLeadDerivesWindow(t *testing.T) {
	am := mustAlias(t)
	content := csvHeader + "CATL,2026Q1,5000,20,Anhui,lithium,2000,2025-12-10,,ModelA\n"
	subs, issues, skipped, _ := parseFile("a.csv", []byte(content), am)
	if skipped {
		t.Fatal("file should not be skipped")
	}
	if len(issues) != 0 {
		t.Fatalf("expected no issues, got %v", issues)
	}
	if len(subs) != 1 {
		t.Fatalf("expected 1 submission, got %d", len(subs))
	}
	if !subs[0].HasWindow {
		t.Fatal("expected window derived from lead time")
	}
	want := subs[0].WindowStart.AddDate(0, 0, 20)
	if !subs[0].WindowEnd.Equal(want) {
		t.Errorf("derived window end = %v, want %v", subs[0].WindowEnd, want)
	}
}

func TestParseRowIncompleteWindowIssue(t *testing.T) {
	am := mustAlias(t)
	content := csvHeader + "CATL,2026Q1,5000,0,Anhui,lithium,2000,2025-12-10,,ModelA\n"
	subs, issues, _, _ := parseFile("a.csv", []byte(content), am)
	if len(subs) != 1 {
		t.Fatalf("expected 1 submission, got %d", len(subs))
	}
	if subs[0].HasWindow {
		t.Error("expected no window when start set without end or lead")
	}
	found := false
	for _, iss := range issues {
		if iss.Type == model.IssueIncompleteWindow {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected incomplete_delivery_window issue, got %v", issues)
	}
}
