package report

import "github.com/oem-battery/capcheck/internal/reconcile"

// ExitCode computes the process exit code from the result and any fatal input
// error. Precedence is: input error (3) > capacity gap (1) > conflict (2) > ok
// (0). Data-quality issues are reported but never change the exit code.
func ExitCode(r *reconcile.Result, inputErr error) int {
	if inputErr != nil {
		return 3
	}
	if r == nil {
		return 0
	}
	if len(r.CapacityGaps) > 0 {
		return 1
	}
	if len(r.MaterialConflicts) > 0 || len(r.LateDeliveries) > 0 {
		return 2
	}
	return 0
}

// ExitReason returns a short human description of an exit code.
func ExitReason(code int) string {
	switch code {
	case 0:
		return "ok"
	case 1:
		return "capacity gap"
	case 2:
		return "quota or delivery conflict"
	case 3:
		return "input error"
	default:
		return "unknown"
	}
}
