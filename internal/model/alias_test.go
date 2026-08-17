package model_test

import (
	"strings"
	"testing"

	"github.com/oem-battery/capcheck/internal/model"
)

func TestAliasMapResolve(t *testing.T) {
	am, err := model.NewAliasMap(map[string][]string{
		"CATL": {"CATL Ltd", "Contemporary Amperex"},
		"BYD":  {"BYD Co"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, raw := range []string{"CATL", "CATL Ltd", "Contemporary Amperex"} {
		if got := am.Resolve(raw); got != "CATL" {
			t.Errorf("Resolve(%q) = %q, want CATL", raw, got)
		}
	}
	if got := am.Resolve("BYD Co"); got != "BYD" {
		t.Errorf("Resolve(BYD Co) = %q, want BYD", got)
	}
	if got := am.Resolve("Unknown"); got != "Unknown" {
		t.Errorf("Resolve(Unknown) = %q, want Unknown", got)
	}
	if !am.IsRegistered("CATL Ltd") {
		t.Error("IsRegistered(CATL Ltd) = false, want true")
	}
	if am.IsRegistered("Unknown") {
		t.Error("IsRegistered(Unknown) = true, want false")
	}
}

func TestAliasMapDuplicateAliasError(t *testing.T) {
	_, err := model.NewAliasMap(map[string][]string{
		"CATL": {"Shared"},
		"BYD":  {"Shared"},
	})
	if err == nil {
		t.Fatal("expected error for alias under two canonical names")
	}
	if !strings.Contains(err.Error(), "Shared") {
		t.Errorf("error should mention Shared, got %v", err)
	}
}

func TestNormalizeName(t *testing.T) {
	cases := map[string]string{
		"  CATL ":     "catl",
		"Catl":        "catl",
		"  BYD   Co ": "byd co",
		"":            "",
	}
	for in, want := range cases {
		if got := model.NormalizeName(in); got != want {
			t.Errorf("NormalizeName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestValidQuarter(t *testing.T) {
	valid := []string{"2026Q1", "2026Q4", "1999Q2"}
	for _, q := range valid {
		if !model.ValidQuarter(q) {
			t.Errorf("ValidQuarter(%q) = false, want true", q)
		}
	}
	invalid := []string{"2026Q5", "2026q", "2026", "Q1", "", "20261", "abcdQ1"}
	for _, q := range invalid {
		if model.ValidQuarter(q) {
			t.Errorf("ValidQuarter(%q) = true, want false", q)
		}
	}
}
