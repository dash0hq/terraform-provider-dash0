package provider

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func planDryRunDashboardConfig(planDryRun bool, displayName string) string {
	return planDryRunDashboardConfigIn(planDryRun, displayName, "default")
}

func planDryRunDashboardConfigIn(planDryRun bool, displayName, dataset string) string {
	return fmt.Sprintf(`
provider "dash0" {
  plan_dry_run = %t
}
resource "dash0_dashboard" "test" {
  dataset = %q
  dashboard_yaml = <<-EOT
    kind: Dashboard
    metadata:
      name: test-dashboard
    spec:
      display:
        name: %s
  EOT
}`, planDryRun, dataset, displayName)
}

func dryRunRequests(mock *mockDash0API, method string) []recordedRequest {
	var result []recordedRequest
	for _, r := range mock.getRequests(method, "/api/dashboards/") {
		if strings.Contains(r.Query, "dryRun=true") {
			result = append(result, r)
		}
	}
	return result
}

// dryRunsSince checks the dry-run PUTs sent after the mark: there are want of them when want is 0,
// at least one otherwise, and each carries bodyText.
func dryRunsSince(mock *mockDash0API, mark *int, want int, bodyText string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		sent := dryRunRequests(mock, http.MethodPut)[*mark:]
		if want == 0 && len(sent) > 0 {
			return fmt.Errorf("got %d dry-run PUTs, want none", len(sent))
		}
		if want > 0 && len(sent) == 0 {
			return fmt.Errorf("got no dry-run PUT")
		}
		for _, r := range sent {
			if !strings.Contains(r.Body, bodyText) {
				return fmt.Errorf("dry-run PUT body %s does not contain %q", r.Body, bodyText)
			}
		}
		return nil
	}
}

func TestIntegration_PlanDryRun_ChecksEachWrite(t *testing.T) {
	mock, factories := setupIntegrationTest(t)
	var mark int
	markNow := func() { mark = len(dryRunRequests(mock, http.MethodPut)) }

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{
				PreConfig: markNow,
				Config:    planDryRunDashboardConfig(true, "Test Dashboard"),
				Check:     dryRunsSince(mock, &mark, 1, "Test Dashboard"),
			},
			{
				PreConfig: markNow,
				Config:    planDryRunDashboardConfig(true, "Test Dashboard (updated)"),
				Check:     dryRunsSince(mock, &mark, 1, "Test Dashboard (updated)"),
			},
			{
				PreConfig: markNow,
				Config:    planDryRunDashboardConfig(true, "Test Dashboard (updated)"),
				Check:     dryRunsSince(mock, &mark, 0, ""),
			},
		},
	})

	deletes := dryRunRequests(mock, http.MethodDelete)
	assert.NotEmpty(t, deletes, "expected a dry-run DELETE when planning the destroy")
	assert.Len(t, mock.getRequests(http.MethodDelete, "/api/dashboards/"), len(deletes)+1, "one real DELETE, at destroy")
}

func TestIntegration_PlanDryRun_ChecksTheCreateOfAReplacement(t *testing.T) {
	mock, factories := setupIntegrationTest(t)
	var originalPath string

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{
				Config: planDryRunDashboardConfig(false, "Test Dashboard"),
				Check: func(s *terraform.State) error {
					originalPath = "/api/dashboards/" + s.RootModule().Resources["dash0_dashboard.test"].Primary.Attributes["origin"]
					return nil
				},
			},
			{
				Config:             planDryRunDashboardConfigIn(true, "Test Dashboard", "other"),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})

	sent := dryRunRequests(mock, http.MethodPut)
	require.NotEmpty(t, sent, "expected a dry-run PUT for the replacement")
	for _, r := range sent {
		assert.NotEqual(t, originalPath, r.Path, "the replacement must be checked as a create, not as an update of the old dashboard")
		assert.Contains(t, r.Query, "dataset=other")
	}
}

func TestIntegration_PlanDryRun_RejectionFailsThePlan(t *testing.T) {
	mock, factories := setupIntegrationTest(t)
	mock.resources["/api/datasets/default"] = []byte(`{"kind":"Dash0Dataset","metadata":{"name":"default"}}`)
	mock.rejectDryRuns("display name is reserved")

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{
				Config:      planDryRunDashboardConfig(true, "Test Dashboard"),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`(?s)Dash0 rejected the planned create.*display name is\s+reserved`),
			},
		},
	})

	for _, r := range mock.getRequests(http.MethodPut, "/api/dashboards/") {
		assert.Contains(t, r.Query, "dryRun=true", "a rejected plan must send no real write")
	}
}

func TestIntegration_PlanDryRun_ChecksLocallyAnAssetOfADatasetDash0DoesNotHave(t *testing.T) {
	mock, factories := setupIntegrationTest(t)
	mock.rejectDryRuns("dataset not found")

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{
				Config:             planDryRunDashboardConfigIn(true, "Test Dashboard", "staging"),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})

	assert.NotEmpty(t, dryRunRequests(mock, http.MethodPut))
	assert.NotEmpty(t, mock.getRequests(http.MethodGet, "/api/datasets/staging"))
}

func TestIntegration_PlanDryRun_ChecksLocallyAnAssetOfTheProviderDatasetDash0DoesNotHave(t *testing.T) {
	mock, factories := setupIntegrationTest(t)
	mock.rejectDryRuns("dataset not found")

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{
				Config: `
provider "dash0" {
  plan_dry_run = true
  dataset      = "staging"
}
resource "dash0_dashboard" "test" {
  dashboard_yaml = <<-EOT
    kind: Dashboard
    metadata:
      name: test-dashboard
    spec:
      display:
        name: Test Dashboard
  EOT
}`,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})

	assert.NotEmpty(t, dryRunRequests(mock, http.MethodPut))
	assert.NotEmpty(t, mock.getRequests(http.MethodGet, "/api/datasets/staging"))
}

func TestIntegration_PlanDryRun_OffSendsNoDryRun(t *testing.T) {
	mock, factories := setupIntegrationTest(t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{Config: planDryRunDashboardConfig(false, "Test Dashboard")},
		},
	})

	assert.Empty(t, dryRunRequests(mock, http.MethodPut))
	assert.Empty(t, dryRunRequests(mock, http.MethodDelete))
}
