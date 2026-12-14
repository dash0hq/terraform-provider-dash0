package planmodifier

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"
)

func TestYAMLSemanticEqual_Description(t *testing.T) {
	modifier := YAMLSemanticEqual()
	assert.Equal(t, "Preserves state when YAML values are semantically equivalent", modifier.Description(context.Background()))
	assert.Equal(t, "Preserves state when YAML values are semantically equivalent", modifier.MarkdownDescription(context.Background()))
}

func TestYAMLSemanticEqual_PlanModifyString(t *testing.T) {
	tests := []struct {
		name         string
		configValue  types.String
		stateValue   types.String
		expectedPlan types.String
		description  string
	}{
		{
			name: "different key ordering - should use state",
			configValue: types.StringValue(`
spec:
  annotations:
    summary: test
    description: desc
`),
			stateValue: types.StringValue(`
spec:
  annotations:
    description: desc
    summary: test
`),
			expectedPlan: types.StringValue(`
spec:
  annotations:
    description: desc
    summary: test
`),
			description: "Should use state value when key ordering differs",
		},
		{
			name: "different quoting styles - should use state",
			configValue: types.StringValue(`
spec:
  labels:
    severity: critical
`),
			stateValue: types.StringValue(`
spec:
  labels:
    severity: "critical"
`),
			expectedPlan: types.StringValue(`
spec:
  labels:
    severity: "critical"
`),
			description: "Should use state value when quoting styles differ",
		},
		{
			name: "actual content difference - should use config",
			configValue: types.StringValue(`
spec:
  labels:
    severity: critical
`),
			stateValue: types.StringValue(`
spec:
  labels:
    severity: warning
`),
			expectedPlan: types.StringValue(`
spec:
  labels:
    severity: critical
`),
			description: "Should use config value when content actually differs",
		},
		{
			name:         "null config - no modification",
			configValue:  types.StringNull(),
			stateValue:   types.StringValue("spec: {}"),
			expectedPlan: types.StringNull(),
			description:  "Should not modify when config is null",
		},
		{
			name:         "unknown config - no modification",
			configValue:  types.StringUnknown(),
			stateValue:   types.StringValue("spec: {}"),
			expectedPlan: types.StringUnknown(),
			description:  "Should not modify when config is unknown",
		},
		{
			name:         "null state (new resource) - use config",
			configValue:  types.StringValue("spec: {}"),
			stateValue:   types.StringNull(),
			expectedPlan: types.StringValue("spec: {}"),
			description:  "Should use config value for new resources",
		},
		{
			name:         "invalid YAML in config - use config (let Terraform handle)",
			configValue:  types.StringValue("invalid: : yaml"),
			stateValue:   types.StringValue("spec: {}"),
			expectedPlan: types.StringValue("invalid: : yaml"),
			description:  "Should use config value when YAML parsing fails",
		},
		{
			name: "different duration formats - should use state (2m vs 2m0s)",
			configValue: types.StringValue(`
spec:
  groups:
    - interval: 2m
      name: test-group
      rules:
        - alert: test-alert
          for: 5m
          expr: test > 0
`),
			stateValue: types.StringValue(`
spec:
  groups:
    - interval: 2m0s
      name: test-group
      rules:
        - alert: test-alert
          for: 5m0s
          expr: test > 0
`),
			expectedPlan: types.StringValue(`
spec:
  groups:
    - interval: 2m0s
      name: test-group
      rules:
        - alert: test-alert
          for: 5m0s
          expr: test > 0
`),
			description: "Should use state value when duration formats differ but represent same duration",
		},
		{
			name: "config without permissions, state with permissions - should use state",
			configValue: types.StringValue(`
spec:
  enabled: true
  plugin:
    kind: http
    spec:
      request:
        url: https://test.example.com
`),
			stateValue: types.StringValue(`
spec:
  enabled: true
  permissions:
    - actions:
        - "synthetic_check:read"
        - "synthetic_check:delete"
      role: admin
    - actions:
        - "synthetic_check:read"
      role: basic_member
  plugin:
    kind: http
    spec:
      request:
        url: https://test.example.com
`),
			expectedPlan: types.StringValue(`
spec:
  enabled: true
  permissions:
    - actions:
        - "synthetic_check:read"
        - "synthetic_check:delete"
      role: admin
    - actions:
        - "synthetic_check:read"
      role: basic_member
  plugin:
    kind: http
    spec:
      request:
        url: https://test.example.com
`),
			description: "Should use state value when config omits permissions (API-added field conditionally ignored)",
		},
		{
			name: "config with permissions, state with different permissions - should use config",
			configValue: types.StringValue(`
spec:
  enabled: true
  permissions:
    - actions:
        - "synthetic_check:read"
      role: admin
  plugin:
    kind: http
    spec:
      request:
        url: https://test.example.com
`),
			stateValue: types.StringValue(`
spec:
  enabled: true
  permissions:
    - actions:
        - "synthetic_check:read"
        - "synthetic_check:delete"
      role: admin
  plugin:
    kind: http
    spec:
      request:
        url: https://test.example.com
`),
			expectedPlan: types.StringValue(`
spec:
  enabled: true
  permissions:
    - actions:
        - "synthetic_check:read"
      role: admin
  plugin:
    kind: http
    spec:
      request:
        url: https://test.example.com
`),
			description: "Should use config value when config includes permissions and they differ (drift detected)",
		},
		{
			name: "complex nested structure with ordering differences - should use state",
			configValue: types.StringValue(`
spec:
  groups:
    - name: test
      rules:
        - alert: TestAlert
          annotations:
            summary: "{{ $labels.reason }}"
            dash0-threshold-critical: "0"
          labels:
            severity: critical
`),
			stateValue: types.StringValue(`
spec:
  groups:
    - name: test
      rules:
        - alert: TestAlert
          annotations:
            dash0-threshold-critical: "0"
            summary: '{{ $labels.reason }}'
          labels:
            severity: "critical"
`),
			expectedPlan: types.StringValue(`
spec:
  groups:
    - name: test
      rules:
        - alert: TestAlert
          annotations:
            dash0-threshold-critical: "0"
            summary: '{{ $labels.reason }}'
          labels:
            severity: "critical"
`),
			description: "Should use state value for complex nested structures with formatting differences",
		},
		{
			name: "config omits zero threshold that state has - drift detected",
			configValue: types.StringValue(`
spec:
  groups:
    - name: test
      rules:
        - alert: TestAlert
          expr: sum(queue_depth) > $__threshold
`),
			stateValue: types.StringValue(`
spec:
  groups:
    - name: test
      rules:
        - alert: TestAlert
          expr: sum(queue_depth) > $__threshold
          annotations:
            dash0-threshold-critical: "0"
`),
			expectedPlan: types.StringValue(`
spec:
  groups:
    - name: test
      rules:
        - alert: TestAlert
          expr: sum(queue_depth) > $__threshold
`),
			description: "A zero threshold is a real value, so removing it from config must show in the plan",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			modifier := YAMLSemanticEqual()

			req := planmodifier.StringRequest{
				ConfigValue: tt.configValue,
				StateValue:  tt.stateValue,
				PlanValue:   tt.configValue, // Plan starts as config value
			}
			resp := &planmodifier.StringResponse{
				PlanValue: tt.configValue, // Initialize with config value
			}

			modifier.PlanModifyString(context.Background(), req, resp)

			assert.Equal(t, tt.expectedPlan, resp.PlanValue, tt.description)
		})
	}
}

// The normalize func is applied to both sides before they are compared, so two
// documents that differ only in a way normalization erases must plan as equal,
// and a normalize func that erases nothing must leave the comparison unchanged.
func TestYAMLSemanticEqualNormalizing_PlanModifyString(t *testing.T) {
	// Moves a top-level `shared` key onto the single rule, mirroring what the
	// check rule resource does with metadata.annotations.
	moveShared := func(in string) string {
		if !strings.HasPrefix(in, "shared: top\n") {
			return in
		}
		return strings.TrimPrefix(in, "shared: top\n") + "  shared: top\n"
	}

	config := "shared: top\nrules:\n  rule: yes\n"
	// What the API returns: the same document with the merge already applied.
	stateMerged := "rules:\n  rule: yes\n  shared: top\n"

	tests := []struct {
		name         string
		normalize    func(string) string
		stateValue   types.String
		expectedPlan types.String
		description  string
	}{
		{
			name:         "normalize makes the two sides equal",
			normalize:    moveShared,
			stateValue:   types.StringValue(stateMerged),
			expectedPlan: types.StringValue(stateMerged),
			description:  "State should win once normalization erases the difference",
		},
		{
			name:         "nil normalize leaves the comparison unchanged",
			normalize:    nil,
			stateValue:   types.StringValue(stateMerged),
			expectedPlan: types.StringValue(config),
			description:  "Without normalization the two documents differ, so the config stands",
		},
		{
			name:         "normalize does not mask a real difference",
			normalize:    moveShared,
			stateValue:   types.StringValue("rules:\n  rule: no\n  shared: top\n"),
			expectedPlan: types.StringValue(config),
			description:  "A difference normalization does not erase must still plan",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			modifier := YAMLSemanticEqualNormalizing(tt.normalize)

			req := planmodifier.StringRequest{
				ConfigValue: types.StringValue(config),
				StateValue:  tt.stateValue,
				PlanValue:   types.StringValue(config),
			}
			resp := &planmodifier.StringResponse{PlanValue: types.StringValue(config)}

			modifier.PlanModifyString(context.Background(), req, resp)

			assert.Equal(t, tt.expectedPlan, resp.PlanValue, tt.description)
		})
	}
}
