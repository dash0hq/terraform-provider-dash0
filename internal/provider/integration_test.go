package provider

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mockDash0API is an in-memory mock of the Dash0 API that stores resources
// keyed by path and tracks all requests for verification.
type mockDash0API struct {
	mu        sync.Mutex
	resources map[string][]byte // path -> last stored body
	requests  []recordedRequest
	// dryRunRejection, when set, is the message of a 400 answered to every dry run.
	dryRunRejection string
}

type recordedRequest struct {
	Method string
	Path   string
	Query  string
	Body   string
}

func newMockDash0API() *mockDash0API {
	return &mockDash0API{
		resources: make(map[string][]byte),
	}
}

func (m *mockDash0API) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()

	var body []byte
	if r.Body != nil {
		body, _ = io.ReadAll(r.Body)
	}

	m.requests = append(m.requests, recordedRequest{
		Method: r.Method,
		Path:   r.URL.Path,
		Query:  r.URL.RawQuery,
		Body:   string(body),
	})

	// Determine the resource key from the path (strip query params from storage key)
	key := r.URL.Path

	if r.URL.Query().Get("dryRun") == "true" {
		w.Header().Set("Content-Type", "application/json")
		if m.dryRunRejection != "" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = fmt.Fprintf(w, `{"error":{"code":400,"message":%q}}`, m.dryRunRejection)
			return
		}
		w.WriteHeader(http.StatusOK)
		if len(body) == 0 {
			body = []byte(`{}`)
		}
		_, _ = w.Write(body)
		return
	}

	switch r.Method {
	case http.MethodPut:
		// Strip null/zero fields before storing, like a real API would
		m.resources[key] = body
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)

	case http.MethodPost:
		m.resources[key] = body
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write(body)

	case http.MethodGet:
		if data, ok := m.resources[key]; ok {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(data)
		} else {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"not found"}`))
		}

	case http.MethodDelete:
		delete(m.resources, key)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))

	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (m *mockDash0API) rejectDryRuns(message string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.dryRunRejection = message
}

func (m *mockDash0API) getRequests(method, pathPrefix string) []recordedRequest {
	m.mu.Lock()
	defer m.mu.Unlock()
	var result []recordedRequest
	for _, r := range m.requests {
		if r.Method == method && strings.HasPrefix(r.Path, pathPrefix) {
			result = append(result, r)
		}
	}
	return result
}

// setupIntegrationTest creates a mock server and configures environment variables
// for the Terraform provider to use it.
func setupIntegrationTest(t *testing.T) (*mockDash0API, map[string]func() (tfprotov6.ProviderServer, error)) {
	mock := newMockDash0API()
	server := httptest.NewServer(mock)
	t.Cleanup(server.Close)

	t.Setenv("DASH0_URL", server.URL)
	t.Setenv("DASH0_AUTH_TOKEN", "auth_test_token")

	factories := map[string]func() (tfprotov6.ProviderServer, error){
		"dash0": providerserver.NewProtocol6WithError(New("test")()),
	}

	return mock, factories
}

// --- Dashboard Integration Tests ---

func TestIntegration_Dashboard_CRUD(t *testing.T) {
	mock, factories := setupIntegrationTest(t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			// Create
			{
				Config: `
provider "dash0" {}
resource "dash0_dashboard" "test" {
  dataset = "default"
  dashboard_yaml = <<-EOT
    kind: Dashboard
    metadata:
      name: test-dashboard
    spec:
      display:
        name: Test Dashboard
  EOT
}`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("dash0_dashboard.test", "dataset", "default"),
					resource.TestCheckResourceAttrSet("dash0_dashboard.test", "origin"),
					func(s *terraform.State) error {
						// Verify the API received a PUT request
						puts := mock.getRequests(http.MethodPut, "/api/dashboards/")
						if len(puts) == 0 {
							return fmt.Errorf("expected at least one PUT to /api/dashboards/, got none")
						}
						// Verify dataset was sent as query parameter
						lastPut := puts[len(puts)-1]
						if !strings.Contains(lastPut.Query, "dataset=default") {
							return fmt.Errorf("expected dataset=default in query, got %s", lastPut.Query)
						}
						// Verify the body is valid JSON (converted from YAML)
						var body map[string]interface{}
						if err := json.Unmarshal([]byte(lastPut.Body), &body); err != nil {
							return fmt.Errorf("PUT body is not valid JSON: %s", err)
						}
						if body["kind"] != "Dashboard" {
							return fmt.Errorf("expected kind=Dashboard, got %v", body["kind"])
						}
						return nil
					},
				),
			},
			// Update
			{
				Config: `
provider "dash0" {}
resource "dash0_dashboard" "test" {
  dataset = "default"
  dashboard_yaml = <<-EOT
    kind: Dashboard
    metadata:
      name: test-dashboard
    spec:
      display:
        name: Test Dashboard (updated)
  EOT
}`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("dash0_dashboard.test", "dataset", "default"),
				),
			},
			// Delete (implicit by removing the resource)
		},
	})

	// After all steps, verify delete was called
	deletes := mock.getRequests(http.MethodDelete, "/api/dashboards/")
	assert.NotEmpty(t, deletes, "expected at least one DELETE to /api/dashboards/")
}

// --- View Integration Tests ---

func TestIntegration_View_CRUD(t *testing.T) {
	mock, factories := setupIntegrationTest(t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			// Create
			{
				Config: `
provider "dash0" {}
resource "dash0_view" "test" {
  dataset = "default"
  view_yaml = <<-EOT
    kind: View
    metadata:
      name: test-view
    spec:
      display:
        name: Test View
  EOT
}`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("dash0_view.test", "dataset", "default"),
					resource.TestCheckResourceAttrSet("dash0_view.test", "origin"),
					func(s *terraform.State) error {
						puts := mock.getRequests(http.MethodPut, "/api/views/")
						if len(puts) == 0 {
							return fmt.Errorf("expected at least one PUT to /api/views/, got none")
						}
						lastPut := puts[len(puts)-1]
						if !strings.Contains(lastPut.Query, "dataset=default") {
							return fmt.Errorf("expected dataset=default in query, got %s", lastPut.Query)
						}
						return nil
					},
				),
			},
			// Update
			{
				Config: `
provider "dash0" {}
resource "dash0_view" "test" {
  dataset = "default"
  view_yaml = <<-EOT
    kind: View
    metadata:
      name: test-view
    spec:
      display:
        name: Test View (updated)
  EOT
}`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("dash0_view.test", "dataset", "default"),
				),
			},
		},
	})

	deletes := mock.getRequests(http.MethodDelete, "/api/views/")
	assert.NotEmpty(t, deletes, "expected at least one DELETE to /api/views/")
}

// --- Synthetic Check Integration Tests ---

func TestIntegration_SyntheticCheck_CRUD(t *testing.T) {
	mock, factories := setupIntegrationTest(t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			// Create
			{
				Config: `
provider "dash0" {}
resource "dash0_synthetic_check" "test" {
  dataset = "default"
  synthetic_check_yaml = <<-EOT
    kind: SyntheticCheck
    metadata:
      name: test-check
    spec:
      plugin:
        kind: http
        spec:
          request:
            url: https://example.com
            method: GET
      schedule:
        interval: 5m
        strategy: all_locations
        locations:
          - us-oregon
  EOT
}`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("dash0_synthetic_check.test", "dataset", "default"),
					resource.TestCheckResourceAttrSet("dash0_synthetic_check.test", "origin"),
					func(s *terraform.State) error {
						puts := mock.getRequests(http.MethodPut, "/api/synthetic-checks/")
						if len(puts) == 0 {
							return fmt.Errorf("expected at least one PUT to /api/synthetic-checks/, got none")
						}
						return nil
					},
				),
			},
		},
	})

	deletes := mock.getRequests(http.MethodDelete, "/api/synthetic-checks/")
	assert.NotEmpty(t, deletes, "expected at least one DELETE to /api/synthetic-checks/")
}

// --- Check Rule Integration Tests ---

func TestIntegration_CheckRule_CRUD(t *testing.T) {
	mock, factories := setupIntegrationTest(t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			// Create
			{
				Config: `
provider "dash0" {}
resource "dash0_check_rule" "test" {
  dataset = "terraform-test"
  check_rule_yaml = <<-EOT
    apiVersion: monitoring.coreos.com/v1
    kind: PrometheusRule
    metadata: {}
    spec:
      groups:
        - name: TestAlerts
          interval: 1m0s
          rules:
            - alert: TestServiceDown
              expr: up{job="test-service"} == 0
              for: 5m0s
              annotations:
                summary: 'Test service is down'
              labels:
                severity: critical
  EOT
}`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("dash0_check_rule.test", "dataset", "terraform-test"),
					resource.TestCheckResourceAttrSet("dash0_check_rule.test", "origin"),
					func(s *terraform.State) error {
						// Verify PUT was called (upsert semantics)
						puts := mock.getRequests(http.MethodPut, "/api/alerting/check-rules/")
						if len(puts) == 0 {
							return fmt.Errorf("expected at least one PUT to /api/alerting/check-rules/, got none")
						}

						// Verify the body contains the Dash0 check rule format (not Prometheus YAML)
						lastPut := puts[len(puts)-1]
						var body map[string]interface{}
						if err := json.Unmarshal([]byte(lastPut.Body), &body); err != nil {
							return fmt.Errorf("PUT body is not valid JSON: %s", err)
						}
						// Dash0 format should have "name" and "expression" fields
						if _, ok := body["name"]; !ok {
							return fmt.Errorf("expected 'name' field in Dash0 check rule format, got: %v", body)
						}
						if _, ok := body["expression"]; !ok {
							return fmt.Errorf("expected 'expression' field in Dash0 check rule format, got: %v", body)
						}
						// Verify dataset in query
						if !strings.Contains(lastPut.Query, "dataset=terraform-test") {
							return fmt.Errorf("expected dataset=terraform-test in query, got %s", lastPut.Query)
						}
						return nil
					},
				),
			},
		},
	})
}

// --- Recording Rule Integration Tests ---

func TestIntegration_RecordingRule_CRUD(t *testing.T) {
	mock, factories := setupIntegrationTest(t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			// Create
			{
				Config: `
provider "dash0" {}
resource "dash0_recording_rule" "test" {
  dataset = "terraform-test"
  recording_rule_yaml = <<-EOT
    apiVersion: monitoring.coreos.com/v1
    kind: PrometheusRule
    metadata:
      name: test-recording-rules
    spec:
      groups:
        - name: TestRecordingGroup
          interval: 1m0s
          rules:
            - record: job:http_requests_total:rate5m
              expr: sum by (job) (rate(http_requests_total[5m]))
              labels:
                env: test
  EOT
}`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("dash0_recording_rule.test", "dataset", "terraform-test"),
					resource.TestCheckResourceAttrSet("dash0_recording_rule.test", "origin"),
					func(s *terraform.State) error {
						// Verify PUT was called (upsert semantics)
						puts := mock.getRequests(http.MethodPut, "/api/recording-rules/")
						if len(puts) == 0 {
							return fmt.Errorf("expected at least one PUT to /api/recording-rules/, got none")
						}
						// Verify the body is valid JSON (converted from YAML)
						lastPut := puts[len(puts)-1]
						var body map[string]interface{}
						if err := json.Unmarshal([]byte(lastPut.Body), &body); err != nil {
							return fmt.Errorf("PUT body is not valid JSON: %s", err)
						}
						if body["kind"] != "PrometheusRule" {
							return fmt.Errorf("expected kind=PrometheusRule, got %v", body["kind"])
						}
						return nil
					},
				),
			},
			// Update
			{
				Config: `
provider "dash0" {}
resource "dash0_recording_rule" "test" {
  dataset = "terraform-test"
  recording_rule_yaml = <<-EOT
    apiVersion: monitoring.coreos.com/v1
    kind: PrometheusRule
    metadata:
      name: test-recording-rules
    spec:
      groups:
        - name: TestRecordingGroup
          interval: 1m0s
          rules:
            - record: job:http_requests_total:rate10m
              expr: sum by (job) (rate(http_requests_total[10m]))
              labels:
                env: staging
  EOT
}`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("dash0_recording_rule.test", "dataset", "terraform-test"),
				),
			},
		},
	})

	deletes := mock.getRequests(http.MethodDelete, "/api/recording-rules/")
	assert.NotEmpty(t, deletes, "expected at least one DELETE to /api/recording-rules/")
}

// --- Notification Channel Integration Tests ---

func TestIntegration_NotificationChannel_CRUD(t *testing.T) {
	mock, factories := setupIntegrationTest(t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			// Create
			{
				Config: `
provider "dash0" {}
resource "dash0_notification_channel" "test" {
  notification_channel_yaml = <<-EOT
    kind: Dash0NotificationChannel
    metadata:
      name: test-channel
    spec:
      type: webhook
      config:
        url: https://example.com/webhook/test
  EOT
}`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("dash0_notification_channel.test", "origin"),
					func(s *terraform.State) error {
						puts := mock.getRequests(http.MethodPut, "/api/notification-channels/")
						if len(puts) == 0 {
							return fmt.Errorf("expected at least one PUT to /api/notification-channels/, got none")
						}
						// Verify the body is valid JSON (converted from YAML)
						lastPut := puts[len(puts)-1]
						var body map[string]interface{}
						if err := json.Unmarshal([]byte(lastPut.Body), &body); err != nil {
							return fmt.Errorf("PUT body is not valid JSON: %s", err)
						}
						if body["kind"] != "Dash0NotificationChannel" {
							return fmt.Errorf("expected kind=Dash0NotificationChannel, got %v", body["kind"])
						}
						// Verify no dataset query parameter (notification channels are org-level)
						if strings.Contains(lastPut.Query, "dataset=") {
							return fmt.Errorf("notification channels should not have a dataset query parameter, got %s", lastPut.Query)
						}
						return nil
					},
				),
			},
			// Update
			{
				Config: `
provider "dash0" {}
resource "dash0_notification_channel" "test" {
  notification_channel_yaml = <<-EOT
    kind: Dash0NotificationChannel
    metadata:
      name: test-channel-updated
    spec:
      type: webhook
      config:
        url: https://example.com/webhook/updated
  EOT
}`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("dash0_notification_channel.test", "origin"),
				),
			},
		},
	})

	deletes := mock.getRequests(http.MethodDelete, "/api/notification-channels/")
	assert.NotEmpty(t, deletes, "expected at least one DELETE to /api/notification-channels/")
}

// --- Time Series Aggregation Integration Tests ---

const tsaIntegrationYaml = `    kind: Dash0TimeSeriesAggregation
    metadata:
      name: integration-rollup
    spec:
      enabled: true
      match:
        metricNameMatcher:
          operator: is
          value: http.server.request.duration
      sample:
        interval: 5m`

const tsaIntegrationUpdatedYaml = `    kind: Dash0TimeSeriesAggregation
    metadata:
      name: integration-rollup
    spec:
      enabled: true
      match:
        metricNameMatcher:
          operator: is
          value: http.server.request.duration
      sample:
        interval: 30m`

func tsaIntegrationConfig(body string) string {
	return fmt.Sprintf(`
provider "dash0" {}
resource "dash0_time_series_aggregation" "test" {
  dataset = "terraform-test"
  time_series_aggregation_yaml = <<-EOT
%s
  EOT
}`, body)
}

func TestIntegration_TimeSeriesAggregation_CRUD(t *testing.T) {
	mock, factories := setupIntegrationTest(t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			// Create
			{
				Config: tsaIntegrationConfig(tsaIntegrationYaml),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("dash0_time_series_aggregation.test", "dataset", "terraform-test"),
					resource.TestCheckResourceAttrSet("dash0_time_series_aggregation.test", "origin"),
					func(s *terraform.State) error {
						puts := mock.getRequests(http.MethodPut, "/api/time-series-aggregations/")
						if len(puts) == 0 {
							return fmt.Errorf("expected at least one PUT to /api/time-series-aggregations/, got none")
						}
						lastPut := puts[len(puts)-1]
						if !strings.Contains(lastPut.Query, "dataset=terraform-test") {
							return fmt.Errorf("expected dataset=terraform-test in query, got %s", lastPut.Query)
						}
						// Creation goes through PUT-to-origin, never POST: POST
						// rejects an origin that already exists.
						if posts := mock.getRequests(http.MethodPost, "/api/time-series-aggregations"); len(posts) > 0 {
							return fmt.Errorf("expected no POST to /api/time-series-aggregations, got %d", len(posts))
						}
						var body map[string]interface{}
						if err := json.Unmarshal([]byte(lastPut.Body), &body); err != nil {
							return fmt.Errorf("PUT body is not valid JSON: %s", err)
						}
						if body["kind"] != "Dash0TimeSeriesAggregation" {
							return fmt.Errorf("expected kind=Dash0TimeSeriesAggregation, got %v", body["kind"])
						}
						// The provider must not stamp a dash0.com/origin label
						// the user did not write; the server derives it from
						// the URL path.
						metadata, _ := body["metadata"].(map[string]interface{})
						if _, ok := metadata["labels"]; ok {
							return fmt.Errorf("PUT body must not carry a metadata.labels block, got %v", metadata["labels"])
						}
						return nil
					},
				),
			},
			// Re-apply the same config: the plan must be empty.
			{
				Config:   tsaIntegrationConfig(tsaIntegrationYaml),
				PlanOnly: true,
			},
			// Update
			{
				Config: tsaIntegrationConfig(tsaIntegrationUpdatedYaml),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("dash0_time_series_aggregation.test", "dataset", "terraform-test"),
					func(s *terraform.State) error {
						puts := mock.getRequests(http.MethodPut, "/api/time-series-aggregations/")
						if len(puts) < 2 {
							return fmt.Errorf("expected a second PUT for the update, got %d", len(puts))
						}
						if !strings.Contains(puts[len(puts)-1].Body, `"interval":"30m"`) {
							return fmt.Errorf("expected the updated interval in the PUT body, got %s", puts[len(puts)-1].Body)
						}
						return nil
					},
				),
			},
		},
	})

	deletes := mock.getRequests(http.MethodDelete, "/api/time-series-aggregations/")
	assert.NotEmpty(t, deletes, "expected at least one DELETE to /api/time-series-aggregations/")
}

// --- Sampling Rule Integration Tests ---

const samplingRuleIntegrationYaml = `    kind: Dash0Sampling
    metadata:
      name: integration-keep-errors
    spec:
      enabled: true
      conditions:
        kind: error
        spec: {}
      rateLimit:
        rate: 1000`

const samplingRuleIntegrationUpdatedYaml = `    kind: Dash0Sampling
    metadata:
      name: integration-keep-errors
    spec:
      enabled: true
      conditions:
        kind: error
        spec: {}
      rateLimit:
        rate: 500`

func samplingRuleIntegrationConfig(body string) string {
	return fmt.Sprintf(`
provider "dash0" {}
resource "dash0_sampling_rule" "test" {
  dataset = "terraform-test"
  sampling_rule_yaml = <<-EOT
%s
  EOT
}`, body)
}

func TestIntegration_SamplingRule_CRUD(t *testing.T) {
	mock, factories := setupIntegrationTest(t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			// Create
			{
				Config: samplingRuleIntegrationConfig(samplingRuleIntegrationYaml),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("dash0_sampling_rule.test", "dataset", "terraform-test"),
					resource.TestCheckResourceAttrSet("dash0_sampling_rule.test", "origin"),
					func(s *terraform.State) error {
						puts := mock.getRequests(http.MethodPut, "/api/sampling-rules/")
						if len(puts) == 0 {
							return fmt.Errorf("expected at least one PUT to /api/sampling-rules/, got none")
						}
						lastPut := puts[len(puts)-1]
						if !strings.Contains(lastPut.Query, "dataset=terraform-test") {
							return fmt.Errorf("expected dataset=terraform-test in query, got %s", lastPut.Query)
						}
						// Creation goes through PUT-to-origin, never POST.
						if posts := mock.getRequests(http.MethodPost, "/api/sampling-rules"); len(posts) > 0 {
							return fmt.Errorf("expected no POST to /api/sampling-rules, got %d", len(posts))
						}
						var body map[string]interface{}
						if err := json.Unmarshal([]byte(lastPut.Body), &body); err != nil {
							return fmt.Errorf("PUT body is not valid JSON: %s", err)
						}
						if body["kind"] != "Dash0Sampling" {
							return fmt.Errorf("expected kind=Dash0Sampling, got %v", body["kind"])
						}
						// The provider stamps exactly one label,
						// dash0.com/dataset, equal to the ?dataset= query
						// (see putSamplingRule).
						metadata, _ := body["metadata"].(map[string]interface{})
						labels, _ := metadata["labels"].(map[string]interface{})
						if len(labels) != 1 || labels["dash0.com/dataset"] != "terraform-test" {
							return fmt.Errorf("expected PUT body labels {dash0.com/dataset: terraform-test}, got %v", metadata["labels"])
						}
						return nil
					},
				),
			},
			// Re-apply the same config: the plan must be empty.
			{
				Config:   samplingRuleIntegrationConfig(samplingRuleIntegrationYaml),
				PlanOnly: true,
			},
			// Update
			{
				Config: samplingRuleIntegrationConfig(samplingRuleIntegrationUpdatedYaml),
				Check: func(s *terraform.State) error {
					puts := mock.getRequests(http.MethodPut, "/api/sampling-rules/")
					if len(puts) < 2 {
						return fmt.Errorf("expected a second PUT for the update, got %d", len(puts))
					}
					if !strings.Contains(puts[len(puts)-1].Body, `"rateLimit":{"rate":500}`) {
						return fmt.Errorf("expected the updated rate limit in the PUT body, got %s", puts[len(puts)-1].Body)
					}
					return nil
				},
			},
		},
	})

	deletes := mock.getRequests(http.MethodDelete, "/api/sampling-rules/")
	assert.NotEmpty(t, deletes, "expected at least one DELETE to /api/sampling-rules/")
}

// --- Signal-to-Metrics Integration Tests ---

const signalToMetricsIntegrationYaml = `    kind: Dash0SignalToMetrics
    metadata:
      name: integration-checkout-errors
    spec:
      enabled: true
      match:
        signal: spans
        filters:
          - key: service.name
            operator: is
            value: checkout
      output:
        name: checkout_errors
        interval: 60s`

const signalToMetricsIntegrationUpdatedYaml = `    kind: Dash0SignalToMetrics
    metadata:
      name: integration-checkout-errors
    spec:
      enabled: true
      match:
        signal: spans
        filters:
          - key: service.name
            operator: is
            value: checkout
      output:
        name: checkout_errors
        interval: 5m`

func signalToMetricsIntegrationConfig(body string) string {
	return fmt.Sprintf(`
provider "dash0" {}
resource "dash0_signal_to_metrics" "test" {
  dataset = "terraform-test"
  signal_to_metrics_yaml = <<-EOT
%s
  EOT
}`, body)
}

func TestIntegration_SignalToMetrics_CRUD(t *testing.T) {
	mock, factories := setupIntegrationTest(t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			// Create
			{
				Config: signalToMetricsIntegrationConfig(signalToMetricsIntegrationYaml),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("dash0_signal_to_metrics.test", "dataset", "terraform-test"),
					resource.TestCheckResourceAttrSet("dash0_signal_to_metrics.test", "origin"),
					func(s *terraform.State) error {
						puts := mock.getRequests(http.MethodPut, "/api/signal-to-metrics/")
						if len(puts) == 0 {
							return fmt.Errorf("expected at least one PUT to /api/signal-to-metrics/, got none")
						}
						lastPut := puts[len(puts)-1]
						if !strings.Contains(lastPut.Query, "dataset=terraform-test") {
							return fmt.Errorf("expected dataset=terraform-test in query, got %s", lastPut.Query)
						}
						// Creation goes through PUT-to-origin, never POST.
						if posts := mock.getRequests(http.MethodPost, "/api/signal-to-metrics"); len(posts) > 0 {
							return fmt.Errorf("expected no POST to /api/signal-to-metrics, got %d", len(posts))
						}
						var body map[string]interface{}
						if err := json.Unmarshal([]byte(lastPut.Body), &body); err != nil {
							return fmt.Errorf("PUT body is not valid JSON: %s", err)
						}
						if body["kind"] != "Dash0SignalToMetrics" {
							return fmt.Errorf("expected kind=Dash0SignalToMetrics, got %v", body["kind"])
						}
						// The dataset label is the only label the provider
						// sends, set so it cannot contradict the query.
						metadata, _ := body["metadata"].(map[string]interface{})
						labels, _ := metadata["labels"].(map[string]interface{})
						if len(labels) != 1 || labels["dash0.com/dataset"] != "terraform-test" {
							return fmt.Errorf("expected PUT body labels {dash0.com/dataset: terraform-test}, got %v", metadata["labels"])
						}
						return nil
					},
				),
			},
			// Re-apply the same config: the plan must be empty.
			{
				Config:   signalToMetricsIntegrationConfig(signalToMetricsIntegrationYaml),
				PlanOnly: true,
			},
			// Update
			{
				Config: signalToMetricsIntegrationConfig(signalToMetricsIntegrationUpdatedYaml),
				Check: func(s *terraform.State) error {
					puts := mock.getRequests(http.MethodPut, "/api/signal-to-metrics/")
					if len(puts) < 2 {
						return fmt.Errorf("expected a second PUT for the update, got %d", len(puts))
					}
					if !strings.Contains(puts[len(puts)-1].Body, `"interval":"5m"`) {
						return fmt.Errorf("expected the updated interval in the PUT body, got %s", puts[len(puts)-1].Body)
					}
					return nil
				},
			},
		},
	})

	deletes := mock.getRequests(http.MethodDelete, "/api/signal-to-metrics/")
	assert.NotEmpty(t, deletes, "expected at least one DELETE to /api/signal-to-metrics/")
}

func evalIntegrationConfig(name, outputKind, threshold string) string {
	output := "kind: " + outputKind
	if threshold != "" {
		output += "\n          spec:\n            threshold: " + threshold
	}
	return fmt.Sprintf(`
provider "dash0" {}
resource "dash0_eval" "test" {
  dataset = "terraform-test"
  eval_yaml = <<-EOT
    kind: Dash0GenerativeAiEvaluation
    metadata:
      name: %s
    spec:
      enabled: true
      display:
        name: Answer relevance
      match:
        filters:
          - key: gen_ai.operation.name
            operator: is_set
      sample:
        rate: 0.25
      judge:
        model: light
        systemPrompt: You judge answers.
        userPrompt: "{{ gen_ai.input.messages }}"
        output:
          %s
  EOT
}`, name, output)
}

// TestIntegration_Eval_ImmutableFieldsReplace runs the
// resource through Terraform: the API refuses to change metadata.name or the
// judge output kind, so those changes must plan a replacement, while any other
// change stays an in-place update under the same origin.
func TestIntegration_Eval_ImmutableFieldsReplace(t *testing.T) {
	mock, factories := setupIntegrationTest(t)
	const address = "dash0_eval.test"
	var origin string

	sameOrigin := func(s *terraform.State) error {
		if got := s.RootModule().Resources[address].Primary.Attributes["origin"]; got != origin {
			return fmt.Errorf("expected origin %s to be kept, got %s", origin, got)
		}
		return nil
	}
	newOrigin := func(s *terraform.State) error {
		got := s.RootModule().Resources[address].Primary.Attributes["origin"]
		if got == origin {
			return fmt.Errorf("expected a new origin after the replacement, got the old one %s", origin)
		}
		if deletes := mock.getRequests(http.MethodDelete, "/api/generative-ai-evaluations/"+origin); len(deletes) != 1 {
			return fmt.Errorf("expected one DELETE of the replaced eval %s, got %d", origin, len(deletes))
		}
		origin = got
		return nil
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{
				Config: evalIntegrationConfig("answer-relevance", "numeric", "0.5"),
				Check: func(s *terraform.State) error {
					origin = s.RootModule().Resources[address].Primary.Attributes["origin"]
					if !strings.HasPrefix(origin, "tf_") {
						return fmt.Errorf("expected a tf_ origin, got %q", origin)
					}
					return nil
				},
			},
			{
				Config:   evalIntegrationConfig("answer-relevance", "numeric", "0.5"),
				PlanOnly: true,
			},
			{
				Config: evalIntegrationConfig("answer-relevance", "numeric", "0.7"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate)},
				},
				Check: sameOrigin,
			},
			{
				Config: evalIntegrationConfig("answer-quality", "numeric", "0.7"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionReplace)},
				},
				Check: newOrigin,
			},
			{
				Config: evalIntegrationConfig("answer-quality", "boolean", ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionReplace)},
				},
				Check: newOrigin,
			},
			{
				Config:   evalIntegrationConfig("answer-quality", "boolean", ""),
				PlanOnly: true,
			},
		},
	})
}

// TestIntegration_SignalToMetrics_OutOfBandDatasetMoveReplaces covers a rule
// moved to another dataset outside Terraform. The mock stores resources by
// path, so like the real backend it finds the rule by origin whatever dataset
// the GET names. The move must surface as a replacement, not an empty plan.
func TestIntegration_SignalToMetrics_OutOfBandDatasetMoveReplaces(t *testing.T) {
	mock, factories := setupIntegrationTest(t)

	var firstOrigin string

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{
				Config: signalToMetricsIntegrationConfig(signalToMetricsIntegrationYaml),
				Check: func(s *terraform.State) error {
					firstOrigin = s.RootModule().Resources["dash0_signal_to_metrics.test"].Primary.Attributes["origin"]
					return nil
				},
			},
			{
				// Move the stored rule to another dataset, as a PUT with
				// ?dataset=other-dataset from outside Terraform would.
				PreConfig: func() {
					mock.mu.Lock()
					defer mock.mu.Unlock()
					key := "/api/signal-to-metrics/" + firstOrigin
					stored, ok := mock.resources[key]
					require.True(t, ok, "the rule must be stored under %s", key)
					moved := strings.Replace(string(stored), `"dash0.com/dataset":"terraform-test"`, `"dash0.com/dataset":"other-dataset"`, 1)
					require.NotEqual(t, string(stored), moved, "the stored rule must carry the dataset label")
					mock.resources[key] = []byte(moved)
				},
				Config: signalToMetricsIntegrationConfig(signalToMetricsIntegrationYaml),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("dash0_signal_to_metrics.test", plancheck.ResourceActionReplace),
					},
				},
				Check: func(s *terraform.State) error {
					attrs := s.RootModule().Resources["dash0_signal_to_metrics.test"].Primary.Attributes
					if attrs["dataset"] != "terraform-test" {
						return fmt.Errorf("expected dataset terraform-test after the replacement, got %s", attrs["dataset"])
					}
					if attrs["origin"] == firstOrigin {
						return fmt.Errorf("expected a new origin after the replacement, got the old one %s", firstOrigin)
					}
					deletes := mock.getRequests(http.MethodDelete, "/api/signal-to-metrics/"+firstOrigin)
					if len(deletes) != 1 {
						return fmt.Errorf("expected one DELETE of the moved rule, got %d", len(deletes))
					}
					if !strings.Contains(deletes[0].Query, "dataset=other-dataset") {
						return fmt.Errorf("expected the DELETE to name the dataset the rule is in, got %s", deletes[0].Query)
					}
					return nil
				},
			},
		},
	})
}

// TestIntegration_SignalToMetrics_OutOfBandDatasetMoveAdoptedWhenDatasetOmitted
// covers the other branch of the dataset-move detection: with `dataset`
// omitted from the resource, a rule moved outside Terraform is adopted. The
// plan is empty, state records the new dataset, and a later update writes to
// the dataset the rule is in instead of moving it back.
func TestIntegration_SignalToMetrics_OutOfBandDatasetMoveAdoptedWhenDatasetOmitted(t *testing.T) {
	mock, factories := setupIntegrationTest(t)

	config := func(body string) string {
		return fmt.Sprintf(`
provider "dash0" {
  dataset = "terraform-test"
}
resource "dash0_signal_to_metrics" "test" {
  signal_to_metrics_yaml = <<-EOT
%s
  EOT
}`, body)
	}

	var firstOrigin string

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{
				Config: config(signalToMetricsIntegrationYaml),
				Check: func(s *terraform.State) error {
					attrs := s.RootModule().Resources["dash0_signal_to_metrics.test"].Primary.Attributes
					firstOrigin = attrs["origin"]
					if attrs["dataset"] != "terraform-test" {
						return fmt.Errorf("expected the provider default dataset terraform-test, got %s", attrs["dataset"])
					}
					return nil
				},
			},
			{
				PreConfig: func() {
					mock.mu.Lock()
					defer mock.mu.Unlock()
					key := "/api/signal-to-metrics/" + firstOrigin
					stored, ok := mock.resources[key]
					require.True(t, ok, "the rule must be stored under %s", key)
					moved := strings.Replace(string(stored), `"dash0.com/dataset":"terraform-test"`, `"dash0.com/dataset":"other-dataset"`, 1)
					require.NotEqual(t, string(stored), moved, "the stored rule must carry the dataset label")
					mock.resources[key] = []byte(moved)
				},
				Config: config(signalToMetricsIntegrationYaml),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("dash0_signal_to_metrics.test", plancheck.ResourceActionNoop),
					},
				},
				Check: func(s *terraform.State) error {
					attrs := s.RootModule().Resources["dash0_signal_to_metrics.test"].Primary.Attributes
					if attrs["dataset"] != "other-dataset" {
						return fmt.Errorf("expected state to adopt dataset other-dataset, got %s", attrs["dataset"])
					}
					if attrs["origin"] != firstOrigin {
						return fmt.Errorf("expected the origin to stay %s, got %s", firstOrigin, attrs["origin"])
					}
					return nil
				},
			},
			{
				Config: config(signalToMetricsIntegrationUpdatedYaml),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("dash0_signal_to_metrics.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: func(s *terraform.State) error {
					puts := mock.getRequests(http.MethodPut, "/api/signal-to-metrics/"+firstOrigin)
					if len(puts) == 0 {
						return fmt.Errorf("expected a PUT to the adopted rule")
					}
					if last := puts[len(puts)-1]; !strings.Contains(last.Query, "dataset=other-dataset") {
						return fmt.Errorf("expected the update to write to dataset other-dataset, got %s", last.Query)
					}
					return nil
				},
			},
		},
	})
}

// --- Dataset Change Forces Recreation ---

func TestIntegration_Dashboard_DatasetChangeRecreates(t *testing.T) {
	mock, factories := setupIntegrationTest(t)

	var firstOrigin string

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			// Create with dataset "default"
			{
				Config: `
provider "dash0" {}
resource "dash0_dashboard" "test" {
  dataset = "default"
  dashboard_yaml = <<-EOT
    kind: Dashboard
    metadata:
      name: test
    spec:
      display:
        name: Test
  EOT
}`,
				Check: func(s *terraform.State) error {
					rs := s.RootModule().Resources["dash0_dashboard.test"]
					firstOrigin = rs.Primary.Attributes["origin"]
					return nil
				},
			},
			// Change dataset → should destroy + recreate with new origin
			{
				Config: `
provider "dash0" {}
resource "dash0_dashboard" "test" {
  dataset = "other-dataset"
  dashboard_yaml = <<-EOT
    kind: Dashboard
    metadata:
      name: test
    spec:
      display:
        name: Test
  EOT
}`,
				Check: func(s *terraform.State) error {
					rs := s.RootModule().Resources["dash0_dashboard.test"]
					newOrigin := rs.Primary.Attributes["origin"]
					if newOrigin == firstOrigin {
						return fmt.Errorf("expected a new origin after dataset change, but got the same: %s", newOrigin)
					}
					return nil
				},
			},
		},
	})

	// Verify delete was called for the old resource
	deletes := mock.getRequests(http.MethodDelete, "/api/dashboards/")
	require.GreaterOrEqual(t, len(deletes), 1, "expected delete during recreation")
}

// --- Import State ---

func TestIntegration_Dashboard_Import(t *testing.T) {
	_, factories := setupIntegrationTest(t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			// Create
			{
				Config: `
provider "dash0" {}
resource "dash0_dashboard" "test" {
  dataset = "default"
  dashboard_yaml = <<-EOT
    kind: Dashboard
    metadata:
      name: test
    spec:
      display:
        name: Test
  EOT
}`,
			},
			// Import
			{
				ResourceName:      "dash0_dashboard.test",
				ImportState:       true,
				ImportStateVerify: false,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					rs := s.RootModule().Resources["dash0_dashboard.test"]
					return fmt.Sprintf("%s,%s", rs.Primary.Attributes["dataset"], rs.Primary.Attributes["origin"]), nil
				},
				ImportStateCheck: func(states []*terraform.InstanceState) error {
					if len(states) != 1 {
						return fmt.Errorf("expected 1 state, got %d", len(states))
					}
					if states[0].Attributes["origin"] == "" {
						return fmt.Errorf("origin is empty after import")
					}
					if states[0].Attributes["dataset"] != "default" {
						return fmt.Errorf("expected dataset=default, got %s", states[0].Attributes["dataset"])
					}
					if states[0].Attributes["dashboard_yaml"] == "" {
						return fmt.Errorf("dashboard_yaml is empty after import")
					}
					return nil
				},
			},
		},
	})
}

// --- Check Rule Prometheus Format Round-Trip ---

func TestIntegration_CheckRule_PrometheusFormatRoundTrip(t *testing.T) {
	_, factories := setupIntegrationTest(t)

	// This test verifies that the Prometheus YAML format is correctly converted
	// to Dash0 API format on create, and back to Prometheus format on read,
	// without losing information or causing state drift.
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
provider "dash0" {}
resource "dash0_check_rule" "test" {
  dataset = "terraform-test"
  check_rule_yaml = %q
}`, basicCheckRuleYaml),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("dash0_check_rule.test", "dataset", "terraform-test"),
					resource.TestCheckResourceAttr("dash0_check_rule.test", "check_rule_yaml", basicCheckRuleYaml),
				),
			},
			// Re-apply same config → should be idempotent (no changes)
			{
				Config: fmt.Sprintf(`
provider "dash0" {}
resource "dash0_check_rule" "test" {
  dataset = "terraform-test"
  check_rule_yaml = %q
}`, basicCheckRuleYaml),
				PlanOnly: true,
			},
		},
	})
}

// --- Verify Auth Header ---

func TestIntegration_AuthHeaderSent(t *testing.T) {
	var authHeader string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		// Return whatever was sent
		body, _ := io.ReadAll(r.Body)
		if len(body) > 0 {
			_, _ = w.Write(body)
		} else {
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer server.Close()

	t.Setenv("DASH0_URL", server.URL)
	t.Setenv("DASH0_AUTH_TOKEN", "auth_my_secret_token")

	// We don't use resource.Test here because we just want to verify the auth header;
	// the simplest way is to check it was sent correctly during a CRUD operation.
	if os.Getenv("TF_ACC") == "1" {
		// Only run this as part of the full integration test suite
		t.Skip("Skipping simple auth test when running full acc tests")
	}

	factories := map[string]func() (tfprotov6.ProviderServer, error){
		"dash0": providerserver.NewProtocol6WithError(New("test")()),
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{
				Config: `
provider "dash0" {}
resource "dash0_dashboard" "test" {
  dataset = "default"
  dashboard_yaml = <<-EOT
    kind: Dashboard
    metadata:
      name: auth-test
    spec: {}
  EOT
}`,
				Check: func(s *terraform.State) error {
					if authHeader != "Bearer auth_my_secret_token" {
						return fmt.Errorf("expected Authorization header 'Bearer auth_my_secret_token', got '%s'", authHeader)
					}
					return nil
				},
			},
		},
	})
}
