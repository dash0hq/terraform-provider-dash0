package converter

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestYAMLEquivalent_RuleLabelsAreCoveredByDriftDetection(t *testing.T) {
	rule := func(kind, labels string) string {
		return "kind: " + kind + "\nmetadata:\n  name: rule\nspec:\n  enabled: true\n" + labels
	}
	for kind, equivalent := range map[string]func(string, string, []string) (bool, error){
		"Dash0Sampling":                    CustomLabelsYAMLEquivalent,
		"Dash0SpamFilter":                  SpamFilterYAMLEquivalent,
		"Dash0TelemetryTransformationRule": TelemetryTransformationRuleYAMLEquivalent,
	} {
		t.Run(kind, func(t *testing.T) {
			labeled := rule(kind, "  labels: [\"cluster:prod-1\", shared]\n")
			for name, tc := range map[string]struct {
				other string
				want  bool
			}{
				"same labels":     {labeled, true},
				"changed label":   {rule(kind, "  labels: [\"cluster:prod-2\", shared]\n"), false},
				"removed labels":  {rule(kind, ""), false},
				"one label fewer": {rule(kind, "  labels: [shared]\n"), false},
			} {
				got, err := equivalent(labeled, tc.other, nil)
				require.NoError(t, err, name)
				assert.Equal(t, tc.want, got, name)
			}
		})
	}
}
