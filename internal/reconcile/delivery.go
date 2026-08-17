package reconcile

import (
	"fmt"
	"time"

	"github.com/oem-battery/capcheck/internal/config"
	"github.com/oem-battery/capcheck/internal/model"
)

// LateDelivery is a delivery window that ends after the corresponding model's
// production node plus the configured tolerance.
type LateDelivery struct {
	Supplier        string    `json:"supplier"`
	Quarter         string    `json:"quarter"`
	VehicleModel    string    `json:"vehicle_model"`
	WindowEnd       time.Time `json:"window_end"`
	ProductionStart time.Time `json:"production_start"`
	ToleranceDays   int       `json:"tolerance_days"`
	LateDays        int       `json:"late_days"`
}

// checkDeliveries compares each delivery window end against the production
// node of its (quarter, vehicle_model). A window ending after the production
// node plus the tolerance is a conflict. Deliveries referencing an unknown
// model are reported as issues rather than conflicts.
func checkDeliveries(subs []model.Submission, cfg *config.Config) ([]LateDelivery, []model.Issue) {
	var late []LateDelivery
	var issues []model.Issue
	warnedModel := make(map[string]bool)
	for _, s := range subs {
		if !s.HasWindow || s.VehicleModel == "" {
			continue
		}
		ps, ok := cfg.ProductionStart(s.Quarter, s.VehicleModel)
		if !ok {
			if !warnedModel[s.VehicleModel] {
				warnedModel[s.VehicleModel] = true
				issues = append(issues, model.Issue{
					Type:   model.IssueUnmatchedModel,
					File:   s.SourceFile,
					Line:   s.LineNumber,
					Detail: fmt.Sprintf("vehicle model %q for quarter %q not found in config", s.VehicleModel, s.Quarter),
				})
			}
			continue
		}
		deadline := ps.AddDate(0, 0, cfg.DeliveryToleranceDays)
		if s.WindowEnd.After(deadline) {
			lateDays := int(s.WindowEnd.Sub(ps).Hours()/24) - cfg.DeliveryToleranceDays
			if lateDays < 0 {
				lateDays = 0
			}
			late = append(late, LateDelivery{
				Supplier:        s.Supplier,
				Quarter:         s.Quarter,
				VehicleModel:    s.VehicleModel,
				WindowEnd:       s.WindowEnd,
				ProductionStart: ps,
				ToleranceDays:   cfg.DeliveryToleranceDays,
				LateDays:        lateDays,
			})
		}
	}
	return late, issues
}
