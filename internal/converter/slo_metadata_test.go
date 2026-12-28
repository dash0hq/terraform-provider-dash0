package converter

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestSLOYAMLEquivalent(t *testing.T) {
	tests := []struct {
		name           string
		labelsA        map[string]interface{}
		annotationsA   map[string]interface{}
		labelsB        map[string]interface{}
		annotationsB   map[string]interface{}
		wantEquivalent bool
	}{
		{
			name:           "same stored metadata",
			labelsA:        map[string]interface{}{"team": "payments"},
			annotationsA:   map[string]interface{}{"dash0.com/display-name": "Checkout availability", "dash0.com/folder-path": "/payments", "owner": "payments-oncall"},
			labelsB:        map[string]interface{}{"team": "payments"},
			annotationsB:   map[string]interface{}{"dash0.com/display-name": "Checkout availability", "dash0.com/folder-path": "/payments", "owner": "payments-oncall"},
			wantEquivalent: true,
		},
		{
			name:           "display name edit",
			annotationsA:   map[string]interface{}{"dash0.com/display-name": "Checkout availability"},
			annotationsB:   map[string]interface{}{"dash0.com/display-name": "Checkout success"},
			wantEquivalent: false,
		},
		{
			name:           "display name removal",
			annotationsA:   map[string]interface{}{"dash0.com/display-name": "Checkout availability"},
			wantEquivalent: false,
		},
		{
			name:           "blank display name",
			annotationsB:   map[string]interface{}{"dash0.com/display-name": "  "},
			wantEquivalent: true,
		},
		{
			name:           "enabled false",
			annotationsB:   map[string]interface{}{"dash0.com/enabled": "false"},
			wantEquivalent: false,
		},
		{
			name:           "enabled true",
			annotationsB:   map[string]interface{}{"dash0.com/enabled": "true"},
			wantEquivalent: true,
		},
		{
			name:           "unparseable enabled",
			annotationsA:   map[string]interface{}{"dash0.com/enabled": "yes"},
			annotationsB:   map[string]interface{}{"dash0.com/enabled": "true"},
			wantEquivalent: true,
		},
		{
			name:           "enabled as a number",
			annotationsA:   map[string]interface{}{"dash0.com/enabled": "0"},
			annotationsB:   map[string]interface{}{"dash0.com/enabled": "false"},
			wantEquivalent: true,
		},
		{
			name:           "unquoted enabled",
			annotationsA:   map[string]interface{}{"dash0.com/enabled": false},
			annotationsB:   map[string]interface{}{"dash0.com/enabled": "false"},
			wantEquivalent: true,
		},
		{
			name:           "built-in alert turned off",
			annotationsB:   map[string]interface{}{"dash0.com/enable-default-check-rules": "false"},
			wantEquivalent: false,
		},
		{
			name:           "built-in alert turned on",
			annotationsB:   map[string]interface{}{"dash0.com/enable-default-check-rules": "true"},
			wantEquivalent: false,
		},
		{
			name:           "built-in alert edit",
			annotationsA:   map[string]interface{}{"dash0.com/enable-default-check-rules": "true"},
			annotationsB:   map[string]interface{}{"dash0.com/enable-default-check-rules": "false"},
			wantEquivalent: false,
		},
		{
			name:           "same built-in alert annotation",
			annotationsA:   map[string]interface{}{"dash0.com/enable-default-check-rules": "false"},
			annotationsB:   map[string]interface{}{"dash0.com/enable-default-check-rules": "false", "dash0.com/built-in-alert-enabled": "false"},
			wantEquivalent: true,
		},
		{
			name:           "empty built-in alert annotation",
			annotationsA:   map[string]interface{}{"dash0.com/enable-default-check-rules": ""},
			wantEquivalent: true,
		},
		{
			name:           "built-in alert state",
			annotationsB:   map[string]interface{}{"dash0.com/built-in-alert-enabled": "false"},
			wantEquivalent: true,
		},
		{
			name:           "folder path edit",
			annotationsA:   map[string]interface{}{"dash0.com/folder-path": "/payments"},
			annotationsB:   map[string]interface{}{"dash0.com/folder-path": "/checkout"},
			wantEquivalent: false,
		},
		{
			name:           "empty folder path",
			annotationsA:   map[string]interface{}{"dash0.com/folder-path": ""},
			wantEquivalent: true,
		},
		{
			name:           "sharing edit",
			annotationsA:   map[string]interface{}{"dash0.com/sharing": "role:basic_member"},
			annotationsB:   map[string]interface{}{"dash0.com/sharing": "role:admin"},
			wantEquivalent: false,
		},
		{
			name:           "user label edit",
			labelsA:        map[string]interface{}{"team": "payments"},
			labelsB:        map[string]interface{}{"team": "checkout"},
			wantEquivalent: false,
		},
		{
			name:           "user label removal",
			labelsA:        map[string]interface{}{"team": "payments"},
			wantEquivalent: false,
		},
		{
			name:           "numeric user label",
			labelsA:        map[string]interface{}{"tier": 1},
			labelsB:        map[string]interface{}{"tier": "1"},
			wantEquivalent: true,
		},
		{
			name:           "user annotation edit",
			annotationsA:   map[string]interface{}{"owner": "payments-oncall"},
			annotationsB:   map[string]interface{}{"owner": "checkout-oncall"},
			wantEquivalent: false,
		},
		{
			name: "server labels",
			labelsB: map[string]interface{}{
				"dash0.com/dataset": "default",
				"dash0.com/id":      "6f1d1c3e-7c43-4f39-9a52-0b7a1d8e1f20",
				"dash0.com/origin":  "tf_0b7a1d8e",
				"dash0.com/source":  "terraform",
				"dash0.com/version": "3",
			},
			wantEquivalent: true,
		},
		{
			name: "server annotations",
			annotationsB: map[string]interface{}{
				"dash0.com/created-at":   "2026-10-01T09:00:00Z",
				"dash0.com/updated-at":   "2026-10-02T09:00:00Z",
				"dash0.com/deleted-at":   "2026-10-03T09:00:00Z",
				"dash0.com/window-start": "2026-10-01T09:00:00Z",
			},
			wantEquivalent: true,
		},
		{
			name:           "unknown dash0 annotation",
			annotationsA:   map[string]interface{}{"dash0.com/owner": "payments-oncall"},
			wantEquivalent: true,
		},
		{
			name:           "dash0 prefix in another case",
			labelsA:        map[string]interface{}{"Dash0.com/Team": "payments"},
			wantEquivalent: true,
		},
		{
			name:           "display name key as a label",
			labelsA:        map[string]interface{}{"dash0.com/display-name": "Checkout availability"},
			wantEquivalent: true,
		},
		{
			name:           "blank user key",
			labelsA:        map[string]interface{}{" ": "payments"},
			wantEquivalent: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			yamlA := sloYAMLWithMetadata(t, tt.labelsA, tt.annotationsA)
			yamlB := sloYAMLWithMetadata(t, tt.labelsB, tt.annotationsB)

			equivalent, err := SLOYAMLEquivalent(yamlA, yamlB, nil)

			require.NoError(t, err)
			assert.Equal(t, tt.wantEquivalent, equivalent, "yamlA:\n%s\nyamlB:\n%s", yamlA, yamlB)
		})
	}
}

func TestSLOYAMLEquivalent_SpecChange(t *testing.T) {
	yamlA := sloYAMLWithMetadata(t, nil, nil)
	yamlB := strings.Replace(yamlA, "service: checkout", "service: payments", 1)
	require.NotEqual(t, yamlA, yamlB)

	equivalent, err := SLOYAMLEquivalent(yamlA, yamlB, nil)

	require.NoError(t, err)
	assert.False(t, equivalent)
}

func TestSLOYAMLEquivalent_APIResponse(t *testing.T) {
	config := `apiVersion: openslo.com/v1
kind: SLO
metadata:
  name: checkout-availability
  labels:
    team: payments
  annotations:
    dash0.com/display-name: Checkout availability
    dash0.com/folder-path: /payments
    owner: payments-oncall
spec:
  service: checkout
  objectives:
    - displayName: 99% availability
      target: 0.99
`
	apiResponse := `{"apiVersion":"openslo.com/v1","kind":"SLO","metadata":{"name":"checkout-availability",` +
		`"labels":{"dash0.com/dataset":"default","dash0.com/id":"6f1d1c3e-7c43-4f39-9a52-0b7a1d8e1f20","dash0.com/origin":"tf_0b7a1d8e","dash0.com/source":"terraform","dash0.com/version":"3","team":"payments"},` +
		`"annotations":{"dash0.com/created-at":"2026-10-01T09:00:00Z","dash0.com/updated-at":"2026-10-02T09:00:00Z","dash0.com/window-start":"2026-10-01T09:00:00Z","dash0.com/enabled":"true","dash0.com/folder-path":"/payments","dash0.com/display-name":"Checkout availability","owner":"payments-oncall"}},` +
		`"spec":{"service":"checkout","objectives":[{"displayName":"99% availability","target":0.99}]}}`

	equivalent, err := SLOYAMLEquivalent(config, apiResponse, nil)

	require.NoError(t, err)
	assert.True(t, equivalent)
}

func TestSLOYAMLEquivalent_ThresholdSLO(t *testing.T) {
	tests := []struct {
		name            string
		configObjective string
		apiObjective    string
		wantEquivalent  bool
	}{
		{
			name:            "op and value",
			configObjective: "op: lte\n      value: 500",
			apiObjective:    `"op":"lte","value":500`,
			wantEquivalent:  true,
		},
		{
			name:            "time slice window and target",
			configObjective: "op: lte\n      value: 500\n      timeSliceWindow: 1m\n      timeSliceTarget: 1",
			apiObjective:    `"op":"lte","value":500,"timeSliceWindow":"1m","timeSliceTarget":1`,
			wantEquivalent:  true,
		},
		{
			name:            "time slice window in seconds",
			configObjective: "op: lte\n      value: 500\n      timeSliceWindow: 60s",
			apiObjective:    `"op":"lte","value":500,"timeSliceWindow":"1m"`,
			wantEquivalent:  true,
		},
		{
			name:            "time slice target as a float",
			configObjective: "op: lte\n      value: 500\n      timeSliceTarget: 1.0",
			apiObjective:    `"op":"lte","value":500,"timeSliceTarget":1`,
			wantEquivalent:  true,
		},
		{
			name:            "zero value",
			configObjective: "op: gt\n      value: 0",
			apiObjective:    `"op":"gt","value":0`,
			wantEquivalent:  true,
		},
		{
			name:            "fractional value",
			configObjective: "op: lt\n      value: 0.25",
			apiObjective:    `"op":"lt","value":0.25`,
			wantEquivalent:  true,
		},
		{
			name:            "op edit",
			configObjective: "op: lt\n      value: 500",
			apiObjective:    `"op":"lte","value":500`,
			wantEquivalent:  false,
		},
		{
			name:            "value edit",
			configObjective: "op: lte\n      value: 400",
			apiObjective:    `"op":"lte","value":500`,
			wantEquivalent:  false,
		},
		{
			name:            "value removal",
			configObjective: "op: lte",
			apiObjective:    `"op":"lte","value":500`,
			wantEquivalent:  false,
		},
		{
			name:            "time slice window edit",
			configObjective: "op: lte\n      value: 500\n      timeSliceWindow: 5m",
			apiObjective:    `"op":"lte","value":500,"timeSliceWindow":"1m"`,
			wantEquivalent:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := thresholdSLOConfig(tt.configObjective)
			apiResponse := thresholdSLOAPIResponse(tt.apiObjective)

			equivalent, err := SLOYAMLEquivalent(config, apiResponse, nil)

			require.NoError(t, err)
			assert.Equal(t, tt.wantEquivalent, equivalent, "config:\n%s\napiResponse:\n%s", config, apiResponse)
		})
	}
}

func TestSLOYAMLEquivalent_RatioTimeslicesSLO(t *testing.T) {
	tests := []struct {
		name            string
		configObjective string
		apiObjective    string
		wantEquivalent  bool
	}{
		{
			name:            "time slice target",
			configObjective: "timeSliceTarget: 0.95",
			apiObjective:    `"timeSliceTarget":0.95`,
			wantEquivalent:  true,
		},
		{
			name:            "time slice window in seconds",
			configObjective: "timeSliceTarget: 0.95\n      timeSliceWindow: 60s",
			apiObjective:    `"timeSliceTarget":0.95,"timeSliceWindow":"1m"`,
			wantEquivalent:  true,
		},
		{
			name:            "time slice target edit",
			configObjective: "timeSliceTarget: 0.9",
			apiObjective:    `"timeSliceTarget":0.95`,
			wantEquivalent:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := ratioTimeslicesSLOConfig(tt.configObjective)
			apiResponse := ratioTimeslicesSLOAPIResponse(tt.apiObjective)

			equivalent, err := SLOYAMLEquivalent(config, apiResponse, nil)

			require.NoError(t, err)
			assert.Equal(t, tt.wantEquivalent, equivalent, "config:\n%s\napiResponse:\n%s", config, apiResponse)
		})
	}
}

func TestSLOYAMLEquivalent_ThresholdBudgetingMethod(t *testing.T) {
	tests := []struct {
		name           string
		configMethod   string
		apiMethod      string
		wantEquivalent bool
	}{
		{
			name:           "occurrences",
			configMethod:   "Occurrences",
			apiMethod:      "Occurrences",
			wantEquivalent: true,
		},
		{
			name:           "time slices to occurrences",
			configMethod:   "Occurrences",
			apiMethod:      "Timeslices",
			wantEquivalent: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := strings.Replace(thresholdSLOConfig("op: lte\n      value: 500"),
				"budgetingMethod: Timeslices", "budgetingMethod: "+tt.configMethod, 1)
			apiResponse := strings.Replace(thresholdSLOAPIResponse(`"op":"lte","value":500`),
				`"budgetingMethod":"Timeslices"`, `"budgetingMethod":"`+tt.apiMethod+`"`, 1)

			equivalent, err := SLOYAMLEquivalent(config, apiResponse, nil)

			require.NoError(t, err)
			assert.Equal(t, tt.wantEquivalent, equivalent, "config:\n%s\napiResponse:\n%s", config, apiResponse)
		})
	}
}

func TestSLOYAMLEquivalent_InvalidYAML(t *testing.T) {
	_, err := SLOYAMLEquivalent("invalid: : yaml", sloYAMLWithMetadata(t, nil, nil), nil)

	assert.Error(t, err)
}

func sloYAMLWithMetadata(t *testing.T, labels, annotations map[string]interface{}) string {
	t.Helper()

	metadata := map[string]interface{}{"name": "checkout-availability"}
	if labels != nil {
		metadata["labels"] = labels
	}
	if annotations != nil {
		metadata["annotations"] = annotations
	}

	document, err := yaml.Marshal(map[string]interface{}{
		"apiVersion": "openslo.com/v1",
		"kind":       "SLO",
		"metadata":   metadata,
		"spec":       map[string]interface{}{"service": "checkout"},
	})
	require.NoError(t, err)

	return string(document)
}

func thresholdSLOConfig(objective string) string {
	return `apiVersion: openslo.com/v1
kind: SLO
metadata:
  name: checkout-p99-latency
  annotations:
    dash0.com/display-name: Checkout p99 latency
spec:
  service: checkout
  budgetingMethod: Timeslices
  indicator:
    spec:
      thresholdMetric:
        metricSource:
          type: Prometheus
          spec:
            query: 'histogram_quantile(0.99, sum(rate({otel_metric_name="http.server.request.duration", service_name="checkout"}[1m]))) * 1000'
  objectives:
    - displayName: "checkout: p99 at most 500 ms"
      target: 0.99
      ` + objective + "\n"
}

func thresholdSLOAPIResponse(objective string) string {
	return `{"apiVersion":"openslo.com/v1","kind":"SLO","metadata":{"name":"checkout-p99-latency",` +
		`"labels":{"dash0.com/dataset":"default","dash0.com/id":"slo_01m9t3j6nwek4vbqeg81gptq2p","dash0.com/origin":"tf_09083f3b","dash0.com/source":"terraform","dash0.com/version":"1"},` +
		`"annotations":{"dash0.com/built-in-alert-enabled":"true","dash0.com/created-at":"2026-12-14T11:03:49Z","dash0.com/display-name":"Checkout p99 latency","dash0.com/enabled":"true","dash0.com/updated-at":"2026-12-14T11:03:49Z","dash0.com/window-start":"2026-12-14T11:03:49Z"}},` +
		`"spec":{"budgetingMethod":"Timeslices","service":"checkout",` +
		`"indicator":{"spec":{"thresholdMetric":{"metricSource":{"spec":{"query":"histogram_quantile(0.99, sum(rate({otel_metric_name=\"http.server.request.duration\", service_name=\"checkout\"}[1m]))) * 1000"},"type":"Prometheus"}}}},` +
		`"objectives":[{"displayName":"checkout: p99 at most 500 ms","target":0.99,` + objective + `}]}}`
}

func ratioTimeslicesSLOConfig(objective string) string {
	return `apiVersion: openslo.com/v1
kind: SLO
metadata:
  name: checkout-availability-minutes
  annotations:
    dash0.com/display-name: Checkout availability by minute
spec:
  service: checkout
  budgetingMethod: Timeslices
  timeWindow:
    - duration: 28d
      isRolling: true
  indicator:
    spec:
      ratioMetric:
        counter: true
        good:
          metricSource:
            type: Prometheus
            spec:
              query: '{otel_metric_name="dash0.spans", service_name="checkout", otel_span_kind="SERVER", otel_span_status_code!="ERROR"}'
        total:
          metricSource:
            type: Prometheus
            spec:
              query: '{otel_metric_name="dash0.spans", service_name="checkout", otel_span_kind="SERVER"}'
  objectives:
    - displayName: 95% success in 99% of minutes
      target: 0.99
      ` + objective + "\n"
}

func ratioTimeslicesSLOAPIResponse(objective string) string {
	return `{"apiVersion":"openslo.com/v1","kind":"SLO","metadata":{"name":"checkout-availability-minutes",` +
		`"labels":{"dash0.com/dataset":"default","dash0.com/id":"slo_01may35352fnpaxync1bdw3jvt","dash0.com/origin":"tf_578cc680","dash0.com/source":"terraform","dash0.com/version":"1"},` +
		`"annotations":{"dash0.com/built-in-alert-enabled":"true","dash0.com/created-at":"2026-12-28T10:29:19Z","dash0.com/display-name":"Checkout availability by minute","dash0.com/enabled":"true","dash0.com/updated-at":"2026-12-28T10:29:19Z","dash0.com/window-start":"2026-12-28T10:29:19Z"}},` +
		`"spec":{"budgetingMethod":"Timeslices","service":"checkout",` +
		`"indicator":{"spec":{"ratioMetric":{"counter":true,` +
		`"good":{"metricSource":{"spec":{"query":"{otel_metric_name=\"dash0.spans\", service_name=\"checkout\", otel_span_kind=\"SERVER\", otel_span_status_code!=\"ERROR\"}"},"type":"Prometheus"}},` +
		`"total":{"metricSource":{"spec":{"query":"{otel_metric_name=\"dash0.spans\", service_name=\"checkout\", otel_span_kind=\"SERVER\"}"},"type":"Prometheus"}}}}},` +
		`"objectives":[{"displayName":"95% success in 99% of minutes","target":0.99,` + objective + `}],` +
		`"timeWindow":[{"duration":"28d","isRolling":true}]}}`
}
