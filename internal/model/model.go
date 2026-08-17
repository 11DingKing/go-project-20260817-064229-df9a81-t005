// Package model defines the domain types shared across the capacity
// reconciliation tool. These types are produced by the input layer and
// consumed by the reconciliation and report layers.
package model

import (
	"regexp"
	"time"
)

// Submission is a single parsed commitment line from a supplier file.
// One line carries the supplier's quarterly committed capacity together with
// one material dependency and one delivery window. Capacity is deduplicated per
// (supplier, quarter) during reconciliation; material quotas are aggregated per
// material across all suppliers.
type Submission struct {
	// RawSupplier is the supplier name exactly as submitted in the file.
	RawSupplier string
	// Supplier is the canonical name after alias resolution.
	Supplier string
	// Quarter is the normalized quarter identifier, e.g. "2026Q1".
	Quarter string
	// Capacity is the committed capacity (units) for the supplier/quarter.
	Capacity int64
	// DeliveryLead is the delivery lead time in days (informational and used
	// to derive a delivery window end when only a start date is supplied).
	DeliveryLead int
	// Region is the supplier's geographical region.
	Region string
	// VehicleModel is the model this delivery serves (may be empty).
	VehicleModel string
	// WindowStart and WindowEnd describe the delivery window.
	WindowStart time.Time
	WindowEnd   time.Time
	// HasWindow reports whether a usable delivery window was parsed.
	HasWindow bool
	// Material is the key raw material name (may be empty).
	Material string
	// MaterialQuota is the claimed quota amount for the material.
	MaterialQuota int64
	// HasMaterial reports whether a material dependency was parsed.
	HasMaterial bool
	// SourceFile is the path of the file the row was read from.
	SourceFile string
	// LineNumber is the 1-based line number within the source file.
	LineNumber int
}

// IssueType enumerates the data-quality issue categories the tool recognises.
type IssueType string

const (
	// IssueDuplicateLine is reported for an exact duplicate row within a file.
	IssueDuplicateLine IssueType = "duplicate_line"
	// IssueNegativeCapacity is reported when a row has a negative capacity.
	IssueNegativeCapacity IssueType = "negative_capacity"
	// IssueEmptyFile is reported when a supplier file contains no rows.
	IssueEmptyFile IssueType = "empty_file"
	// IssueMalformedRow is reported for a row that cannot be parsed.
	IssueMalformedRow IssueType = "malformed_row"
	// IssueMalformedHeader is reported when the CSV header does not match.
	IssueMalformedHeader IssueType = "malformed_header"
	// IssueInconsistentCapacity is reported when the same supplier/quarter
	// reports different capacity values across rows.
	IssueInconsistentCapacity IssueType = "inconsistent_capacity"
	// IssueAliasInconsistency is reported when supplier name variants look like
	// the same supplier but are not reconciled by the alias configuration.
	IssueAliasInconsistency IssueType = "alias_inconsistency"
	// IssueUnconfiguredMaterial is reported for a material without a limit.
	IssueUnconfiguredMaterial IssueType = "unconfigured_material"
	// IssueUnmatchedModel is reported for a delivery referencing an unknown model.
	IssueUnmatchedModel IssueType = "unmatched_model"
	// IssueDuplicateMaterial is reported when a supplier declares the same
	// material more than once.
	IssueDuplicateMaterial IssueType = "duplicate_material_allocation"
	// IssueIncompleteWindow is reported when a delivery start is present but
	// neither an end date nor a lead time can derive the window end.
	IssueIncompleteWindow IssueType = "incomplete_delivery_window"
)

// Issue describes a non-fatal data-quality problem found while reading inputs.
// Issues are always reported but do not by themselves change the exit code.
type Issue struct {
	Type     IssueType `json:"type"`
	File     string    `json:"file,omitempty"`
	Line     int       `json:"line,omitempty"`
	Supplier string    `json:"supplier,omitempty"`
	Detail   string    `json:"detail"`
}

var quarterRe = regexp.MustCompile(`^\d{4}Q[1-4]$`)

// ValidQuarter reports whether q is a normalized quarter such as "2026Q1".
func ValidQuarter(q string) bool {
	return quarterRe.MatchString(q)
}
