package provider

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	dash0 "github.com/dash0hq/dash0-api-client-go"
	"github.com/dash0hq/terraform-provider-dash0/internal/provider/client"
)

const awsLogGroupPolicyResourceName = "dash0_aws_log_group_policy.test"

const basicAwsLogGroupPolicyYaml = `apiVersion: dash0.com/v1alpha1
kind: Dash0AwsLogGroupInstrumentationPolicy
spec:
  rules:
    - conditions:
        - key: dash0.cloud.tags.dash0-terraform-acc-test
          operator: is
          value: "true"`

const updatedAwsLogGroupPolicyYaml = `apiVersion: dash0.com/v1alpha1
kind: Dash0AwsLogGroupInstrumentationPolicy
spec:
  rules:
    - conditions:
        - key: dash0.cloud.tags.dash0-terraform-acc-test
          operator: is_one_of
          values: ["true", "yes"]`

// TestAccAwsLogGroupPolicyResource writes the log-group policy of the AWS
// integration in DASH0_AWS_INTEGRATION_ID and deletes it with `keep` at the
// end. It skips when the integration already has a policy, so it never
// overwrites one.
func TestAccAwsLogGroupPolicyResource(t *testing.T) {
	if os.Getenv("TF_ACC") != "1" {
		t.Skip("Acceptance tests skipped unless TF_ACC=1")
	}
	integrationID := os.Getenv("DASH0_AWS_INTEGRATION_ID")
	if integrationID == "" {
		t.Skip("DASH0_AWS_INTEGRATION_ID must be set to the id of a test AWS integration")
	}
	testAccPreCheck(t)
	if err := testAccCheckAwsLogGroupPolicyGone(integrationID)(nil); err != nil {
		t.Skipf("integration %s must have no active log-group policy: %s", integrationID, err)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckAwsLogGroupPolicyGone(integrationID),
		Steps: []resource.TestStep{
			{
				Config: testAccAwsLogGroupPolicyResourceConfig(integrationID, basicAwsLogGroupPolicyYaml),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(awsLogGroupPolicyResourceName, "integration_id", integrationID),
					resource.TestCheckResourceAttr(awsLogGroupPolicyResourceName, "aws_log_group_policy_yaml", basicAwsLogGroupPolicyYaml),
					resource.TestCheckResourceAttr(awsLogGroupPolicyResourceName, "deletion_disposition", "keep"),
					resource.TestCheckResourceAttrSet(awsLogGroupPolicyResourceName, "origin"),
				),
			},
			{
				ResourceName:                         awsLogGroupPolicyResourceName,
				ImportState:                          true,
				ImportStateId:                        integrationID,
				ImportStateVerifyIdentifierAttribute: "integration_id",
				ImportStateCheck: func(states []*terraform.InstanceState) error {
					if len(states) != 1 {
						return fmt.Errorf("expected 1 state, got %d", len(states))
					}
					if got := states[0].Attributes["integration_id"]; got != integrationID {
						return fmt.Errorf("expected integration_id %q, got %q", integrationID, got)
					}
					return nil
				},
			},
			{
				Config: testAccAwsLogGroupPolicyResourceConfig(integrationID, updatedAwsLogGroupPolicyYaml),
				Check:  resource.TestCheckResourceAttr(awsLogGroupPolicyResourceName, "aws_log_group_policy_yaml", updatedAwsLogGroupPolicyYaml),
			},
		},
	})
}

func testAccAwsLogGroupPolicyResourceConfig(integrationID, policyYaml string) string {
	return fmt.Sprintf(`
provider "dash0" {}

resource "dash0_aws_log_group_policy" "test" {
  integration_id            = %q
  aws_log_group_policy_yaml = %q
}
`, integrationID, policyYaml)
}

// testAccCheckAwsLogGroupPolicyGone fails unless the integration has no
// policy or only a deletion tombstone.
func testAccCheckAwsLogGroupPolicyGone(integrationID string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		c, err := client.NewDash0Client(
			os.Getenv("DASH0_URL"),
			dash0.StaticAuthTokenProvider(os.Getenv("DASH0_AUTH_TOKEN")),
			false,
			"test",
			3,
			"",
		)
		if err != nil {
			return fmt.Errorf("error creating client: %w", err)
		}
		policyJSON, origin, err := c.GetAwsLogGroupPolicy(context.Background(), integrationID)
		if dash0.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("error retrieving AWS log-group policy: %w", err)
		}
		if !isSoftDeleted(policyJSON) {
			return fmt.Errorf("expected no active log-group policy, got origin %q and %s", origin, policyJSON)
		}
		return nil
	}
}
