package diary

import "calorie_tracker/internal/app/entity"

// MetricIDs are the key-metric tiles, in their default order.
var MetricIDs = []string{"weight", "tdee", "deficit", "macros", "training", "goal", "pfc"}

// Preferences is the saved tile order and its version.
type Preferences struct {
	MetricOrder []string
	Version     int64
}

// CheckMetricOrder fails unless order holds every tile exactly once.
func CheckMetricOrder(order []string) error {
	bad := entity.Invalid("Порядок должен содержать каждую плитку ровно один раз.")
	if len(order) != len(MetricIDs) {
		return bad
	}
	seen := map[string]bool{}
	for _, id := range order {
		seen[id] = true
	}
	for _, id := range MetricIDs {
		if !seen[id] {
			return bad
		}
	}
	return nil
}
