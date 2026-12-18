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
)

func planDryRunDashboardConfig(planDryRun bool, displayName string) string {
	return fmt.Sprintf(`
provider "dash0" {
  plan_dry_run = %t
}
resource "dash0_dashboard" "test" {
  dataset = "default"
  dashboard_yaml = <<-EOT
    kind: Dashboard
    metadata:
      name: test-dashboard
    spec:
      display:
        name: %s
  EOT
}`, planDryRun, displayName)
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

func expectDryRuns(mock *mockDash0API, method string, atLeast int) resource.TestCheckFunc {
	return func(*terraform.State) error {
		if got := len(dryRunRequests(mock, method)); got < atLeast {
			return fmt.Errorf("got %d dry-run %s requests, want at least %d", got, method, atLeast)
		}
		return nil
	}
}

func TestIntegration_PlanDryRun_ChecksEachWrite(t *testing.T) {
	mock, factories := setupIntegrationTest(t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{
				Config: planDryRunDashboardConfig(true, "Test Dashboard"),
				Check:  expectDryRuns(mock, http.MethodPut, 1),
			},
			{
				Config: planDryRunDashboardConfig(true, "Test Dashboard (updated)"),
				Check:  expectDryRuns(mock, http.MethodPut, 2),
			},
		},
	})

	assert.NotEmpty(t, dryRunRequests(mock, http.MethodDelete), "expected a dry-run DELETE when planning the destroy")
}

func TestIntegration_PlanDryRun_RejectionFailsThePlan(t *testing.T) {
	mock, factories := setupIntegrationTest(t)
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
