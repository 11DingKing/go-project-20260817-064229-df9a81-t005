// Package input reads and parses supplier submission files and reports
// data-quality issues such as duplicate rows, negative capacities and supplier
// name alias inconsistencies. Files are read concurrently; a missing or
// unreadable file is skipped and recorded rather than aborting the run.
package input

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/oem-battery/capcheck/internal/model"
)

// expectedHeader is the required (case-insensitive) CSV column order.
var expectedHeader = []string{
	"supplier", "quarter", "committed_capacity", "delivery_lead_days", "region",
	"material", "material_quota", "delivery_window_start", "delivery_window_end", "vehicle_model",
}

const numCols = 10

// parseFile parses one supplier file's content into submissions and issues.
// When the file is unusable (e.g. a bad header) fileSkipped is true and reason
// explains why; otherwise the file contributes its valid rows.
func parseFile(path string, content []byte, am *model.AliasMap) (subs []model.Submission, issues []model.Issue, fileSkipped bool, reason string) {
	reader := csv.NewReader(bytes.NewReader(content))
	reader.FieldsPerRecord = -1
	records, err := reader.ReadAll()
	if err != nil {
		return nil, []model.Issue{{Type: model.IssueMalformedHeader, File: path, Detail: fmt.Sprintf("csv parse error: %v", err)}}, true, "malformed csv"
	}
	if len(records) == 0 {
		return nil, []model.Issue{{Type: model.IssueEmptyFile, File: path, Detail: "file has no rows"}}, false, ""
	}
	if !headerMatches(records[0]) {
		return nil, []model.Issue{{Type: model.IssueMalformedHeader, File: path, Detail: fmt.Sprintf("unexpected header %v; expected %v", records[0], expectedHeader)}}, true, "malformed header"
	}

	seen := make(map[string]bool)
	for i, rec := range records[1:] {
		line := i + 2 // header occupies line 1
		sig := strings.Join(rec, "\x00")
		if seen[sig] {
			issues = append(issues, model.Issue{Type: model.IssueDuplicateLine, File: path, Line: line, Detail: "duplicate row"})
			continue
		}
		seen[sig] = true
		if len(rec) != numCols {
			issues = append(issues, model.Issue{Type: model.IssueMalformedRow, File: path, Line: line, Detail: fmt.Sprintf("expected %d columns, got %d", numCols, len(rec))})
			continue
		}
		s, iss, ok := parseRow(path, line, rec, am)
		issues = append(issues, iss...)
		if ok {
			subs = append(subs, s)
		}
	}
	return subs, issues, false, ""
}

func headerMatches(header []string) bool {
	if len(header) != numCols {
		return false
	}
	for i, h := range header {
		if strings.TrimSpace(strings.ToLower(h)) != expectedHeader[i] {
			return false
		}
	}
	return true
}

// parseRow parses a single CSV record into a Submission. When the row is
// unusable, ok is false and the returned issues explain the problem.
func parseRow(path string, line int, rec []string, am *model.AliasMap) (model.Submission, []model.Issue, bool) {
	var issues []model.Issue
	s := model.Submission{SourceFile: path, LineNumber: line}

	s.RawSupplier = strings.TrimSpace(rec[0])
	s.Quarter = strings.ToUpper(strings.TrimSpace(rec[1]))
	capStr := strings.TrimSpace(rec[2])
	leadStr := strings.TrimSpace(rec[3])
	s.Region = strings.TrimSpace(rec[4])
	materialStr := strings.TrimSpace(rec[5])
	quotaStr := strings.TrimSpace(rec[6])
	wsStr := strings.TrimSpace(rec[7])
	weStr := strings.TrimSpace(rec[8])
	s.VehicleModel = strings.TrimSpace(rec[9])

	if s.RawSupplier == "" {
		return s, append(issues, malformed(path, line, "empty supplier")), false
	}
	if !model.ValidQuarter(s.Quarter) {
		return s, append(issues, malformed(path, line, fmt.Sprintf("invalid quarter %q", rec[1]))), false
	}
	cap, err := strconv.ParseInt(capStr, 10, 64)
	if err != nil {
		return s, append(issues, malformed(path, line, fmt.Sprintf("invalid committed_capacity %q", capStr))), false
	}
	if cap < 0 {
		return s, append(issues, model.Issue{Type: model.IssueNegativeCapacity, File: path, Line: line, Supplier: s.RawSupplier, Detail: fmt.Sprintf("negative capacity %d", cap)}), false
	}
	s.Capacity = cap

	if leadStr != "" {
		lead, err := strconv.Atoi(leadStr)
		if err != nil || lead < 0 {
			return s, append(issues, malformed(path, line, fmt.Sprintf("invalid delivery_lead_days %q", leadStr))), false
		}
		s.DeliveryLead = lead
	}

	if materialStr != "" {
		quota, err := strconv.ParseInt(quotaStr, 10, 64)
		if err != nil || quota < 0 {
			return s, append(issues, malformed(path, line, fmt.Sprintf("invalid material_quota %q", quotaStr))), false
		}
		s.Material = materialStr
		s.MaterialQuota = quota
		s.HasMaterial = true
	}

	wsSet := wsStr != ""
	weSet := weStr != ""
	if wsSet || weSet {
		var ws, we time.Time
		if wsSet {
			t, err := time.Parse("2006-01-02", wsStr)
			if err != nil {
				return s, append(issues, malformed(path, line, fmt.Sprintf("invalid delivery_window_start %q", wsStr))), false
			}
			ws = t
		}
		if weSet {
			t, err := time.Parse("2006-01-02", weStr)
			if err != nil {
				return s, append(issues, malformed(path, line, fmt.Sprintf("invalid delivery_window_end %q", weStr))), false
			}
			we = t
		}
		switch {
		case weSet:
			s.WindowStart, s.WindowEnd, s.HasWindow = ws, we, true
		case wsSet && s.DeliveryLead > 0:
			s.WindowStart = ws
			s.WindowEnd = ws.AddDate(0, 0, s.DeliveryLead)
			s.HasWindow = true
		default:
			issues = append(issues, model.Issue{Type: model.IssueIncompleteWindow, File: path, Line: line, Detail: "delivery_window_start set but no end and no delivery_lead_days"})
		}
	}

	s.Supplier = am.Resolve(s.RawSupplier)
	return s, issues, true
}

func malformed(path string, line int, detail string) model.Issue {
	return model.Issue{Type: model.IssueMalformedRow, File: path, Line: line, Detail: detail}
}
