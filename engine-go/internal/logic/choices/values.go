package choices

import (
	"slices"
	"strings"
)

// nested puts a value named rules.sim_swap.points inside its sections.
func nested(name string, value any) map[string]any {
	parts := strings.Split(name, ".")
	last := len(parts) - 1
	values := map[string]any{parts[last]: value}
	for _, section := range slices.Backward(parts[:last]) {
		values = map[string]any{section: values}
	}
	return values
}
