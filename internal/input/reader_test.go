package input

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/oem-battery/capcheck/internal/model"
)

func newLoader(files []string, am *model.AliasMap) *Loader {
	return &Loader{files: files, aliasMap: am}
}

func writeCSV(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return p
}

const catlRow = "CATL,2026Q1,5000,30,Anhui,lithium,2000,2025-12-01,2026-01-10,ModelA\n"
const bydRow = "BYD,2026Q1,3000,25,Shenzhen,cobalt,500,2025-12-15,2026-01-12,ModelA\n"

func TestLoadAllFilesPresent(t *testing.T) {
	am, _ := model.NewAliasMap(nil)
	dir := t.TempDir()
	a := writeCSV(t, dir, "a.csv", csvHeader+catlRow)
	b := writeCSV(t, dir, "b.csv", csvHeader+bydRow)
	res := newLoader([]string{a, b}, am).Load(context.Background())
	if len(res.Submissions) != 2 {
		t.Fatalf("expected 2 submissions, got %d", len(res.Submissions))
	}
	if len(res.Skipped) != 0 {
		t.Fatalf("expected no skipped files, got %v", res.Skipped)
	}
}

func TestLoadSkipsMissingFileAndRecovers(t *testing.T) {
	am, _ := model.NewAliasMap(nil)
	dir := t.TempDir()
	present := writeCSV(t, dir, "present.csv", csvHeader+catlRow)
	missing := filepath.Join(dir, "missing.csv")

	// First load: missing file is skipped, present file is processed.
	res := newLoader([]string{present, missing}, am).Load(context.Background())
	if len(res.Submissions) != 1 {
		t.Fatalf("expected 1 submission (present only), got %d", len(res.Submissions))
	}
	if len(res.Skipped) != 1 {
		t.Fatalf("expected 1 skipped file, got %d", len(res.Skipped))
	}
	if !strings.Contains(res.Skipped[0], "not found") {
		t.Errorf("expected skip reason 'not found', got %q", res.Skipped[0])
	}

	// Failure recovery: create the previously missing file and reload.
	writeCSV(t, dir, "missing.csv", csvHeader+bydRow)
	res2 := newLoader([]string{present, missing}, am).Load(context.Background())
	if len(res2.Submissions) != 2 {
		t.Fatalf("after recovery expected 2 submissions, got %d", len(res2.Submissions))
	}
	if len(res2.Skipped) != 0 {
		t.Errorf("after recovery expected 0 skipped, got %v", res2.Skipped)
	}
}

func TestLoadCancelledContextSkipsFiles(t *testing.T) {
	am, _ := model.NewAliasMap(nil)
	dir := t.TempDir()
	files := make([]string, 0, 3)
	for i := 0; i < 3; i++ {
		files = append(files, writeCSV(t, dir, string(rune('a'+i))+".csv", csvHeader+catlRow))
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	res := newLoader(files, am).Load(ctx)
	if len(res.Submissions) != 0 {
		t.Fatalf("cancelled context should yield 0 submissions, got %d", len(res.Submissions))
	}
	if len(res.Skipped) != 3 {
		t.Fatalf("expected 3 skipped files, got %d", len(res.Skipped))
	}
	for _, s := range res.Skipped {
		if !strings.Contains(s, "cancelled") {
			t.Errorf("expected 'cancelled' skip reason, got %q", s)
		}
	}
}

func TestLoadIdempotent(t *testing.T) {
	am, _ := model.NewAliasMap(nil)
	dir := t.TempDir()
	a := writeCSV(t, dir, "a.csv", csvHeader+catlRow)
	l := newLoader([]string{a}, am)
	r1 := l.Load(context.Background())
	time.Sleep(5 * time.Millisecond)
	r2 := l.Load(context.Background())
	if len(r1.Submissions) != len(r2.Submissions) {
		t.Fatalf("non-idempotent submission count: %d vs %d", len(r1.Submissions), len(r2.Submissions))
	}
	if len(r1.Issues) != len(r2.Issues) {
		t.Fatalf("non-idempotent issue count: %d vs %d", len(r1.Issues), len(r2.Issues))
	}
}

func TestLoadAliasInconsistency(t *testing.T) {
	// "CATL" and "Catl" normalize identically but no alias reconciles them.
	am, _ := model.NewAliasMap(nil)
	content := csvHeader +
		"CATL,2026Q1,5000,30,Anhui,lithium,2000,2025-12-01,2026-01-10,ModelA\n" +
		"Catl,2026Q1,5000,30,Anhui,cobalt,500,2025-12-01,2026-01-10,ModelA\n"
	p := writeCSV(t, t.TempDir(), "a.csv", content)
	res := newLoader([]string{p}, am).Load(context.Background())
	found := false
	for _, iss := range res.Issues {
		if iss.Type == model.IssueAliasInconsistency {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected alias_inconsistency issue, got %v", res.Issues)
	}
}
