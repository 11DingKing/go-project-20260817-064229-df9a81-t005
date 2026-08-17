// Package config loads and validates the JSON configuration that drives the
// capacity reconciliation tool: the list of supplier files, the quarterly
// demand forecast with per-quarter production nodes, the raw-material quota
// limits, the delivery tolerance and the supplier alias table.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/oem-battery/capcheck/internal/model"
)

// DemandEntry is a quarterly demand figure and the production node for a model
// in that quarter. Deliveries for the same (quarter, vehicle_model) must arrive
// before ProductionStart plus the delivery tolerance.
type DemandEntry struct {
	Quarter         string `json:"quarter"`
	VehicleModel    string `json:"vehicle_model"`
	Demand          int64  `json:"demand"`
	ProductionStart string `json:"production_start"`
}

// Config is the tool configuration loaded from JSON.
type Config struct {
	SupplierFiles         []string            `json:"supplier_files"`
	DemandForecast        []DemandEntry       `json:"demand_forecast"`
	MaterialQuotaLimits   map[string]int64    `json:"material_quota_limits"`
	DeliveryToleranceDays int                 `json:"delivery_tolerance_days"`
	SupplierAliases       map[string][]string `json:"supplier_aliases"`
	OutputPath            string              `json:"output_path"`

	// Derived, non-serialized state populated by validate.
	baseDir          string
	productionStarts map[string]time.Time
	aliasMap         *model.AliasMap
}

// Load reads, parses and validates the config file at path. Relative
// supplier_files entries are resolved against the config file's directory.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config %q: %w", path, err)
	}
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("parse config %q: %w", path, err)
	}
	c.baseDir = filepath.Dir(path)
	if err := c.validate(); err != nil {
		return nil, err
	}
	return &c, nil
}

func (c *Config) validate() error {
	if len(c.SupplierFiles) == 0 {
		return fmt.Errorf("config: supplier_files must not be empty")
	}
	if len(c.DemandForecast) == 0 {
		return fmt.Errorf("config: demand_forecast must not be empty")
	}
	if c.DeliveryToleranceDays < 0 {
		return fmt.Errorf("config: delivery_tolerance_days must be >= 0")
	}

	c.productionStarts = make(map[string]time.Time)
	seen := make(map[string]bool)
	for i := range c.DemandForecast {
		d := &c.DemandForecast[i]
		d.Quarter = normalizeQuarter(d.Quarter)
		d.VehicleModel = strings.TrimSpace(d.VehicleModel)
		if !model.ValidQuarter(d.Quarter) {
			return fmt.Errorf("config: demand entry has invalid quarter %q", d.Quarter)
		}
		if d.VehicleModel == "" {
			return fmt.Errorf("config: demand entry for quarter %q has empty vehicle_model", d.Quarter)
		}
		if d.Demand < 0 {
			return fmt.Errorf("config: demand for %s/%s is negative", d.Quarter, d.VehicleModel)
		}
		if d.ProductionStart == "" {
			return fmt.Errorf("config: demand entry for %s/%s has empty production_start", d.Quarter, d.VehicleModel)
		}
		t, err := time.Parse("2006-01-02", d.ProductionStart)
		if err != nil {
			return fmt.Errorf("config: demand entry for %s/%s has invalid production_start %q", d.Quarter, d.VehicleModel, d.ProductionStart)
		}
		key := d.Quarter + "|" + d.VehicleModel
		if seen[key] {
			return fmt.Errorf("config: duplicate demand entry for %s/%s", d.Quarter, d.VehicleModel)
		}
		seen[key] = true
		c.productionStarts[key] = t
	}

	for mat, lim := range c.MaterialQuotaLimits {
		if strings.TrimSpace(mat) == "" {
			return fmt.Errorf("config: material_quota_limits has an empty material name")
		}
		if lim < 0 {
			return fmt.Errorf("config: material_quota_limits for %q is negative", mat)
		}
	}

	am, err := model.NewAliasMap(c.SupplierAliases)
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	c.aliasMap = am
	return nil
}

func normalizeQuarter(q string) string {
	return strings.ToUpper(strings.TrimSpace(q))
}

// DemandByQuarter sums demand per quarter across all models.
func (c *Config) DemandByQuarter() map[string]int64 {
	m := make(map[string]int64)
	for _, d := range c.DemandForecast {
		m[d.Quarter] += d.Demand
	}
	return m
}

// ProductionStart returns the production node for a (quarter, model) pair.
func (c *Config) ProductionStart(quarter, model string) (time.Time, bool) {
	t, ok := c.productionStarts[quarter+"|"+model]
	return t, ok
}

// AliasMap returns the resolved supplier alias map.
func (c *Config) AliasMap() *model.AliasMap { return c.aliasMap }

// ResolvedSupplierFiles returns supplier file paths with relative entries
// resolved against the config file's directory.
func (c *Config) ResolvedSupplierFiles() []string {
	out := make([]string, len(c.SupplierFiles))
	for i, f := range c.SupplierFiles {
		if filepath.IsAbs(f) {
			out[i] = f
		} else {
			out[i] = filepath.Join(c.baseDir, f)
		}
	}
	return out
}

// Quarters returns the sorted set of quarters present in the demand forecast.
func (c *Config) Quarters() []string {
	seen := make(map[string]bool)
	for _, d := range c.DemandForecast {
		seen[d.Quarter] = true
	}
	out := make([]string, 0, len(seen))
	for q := range seen {
		out = append(out, q)
	}
	sortStrings(out)
	return out
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j-1] > s[j]; j-- {
			s[j-1], s[j] = s[j], s[j-1]
		}
	}
}
