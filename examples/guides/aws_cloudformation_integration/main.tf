terraform {
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = ">= 5.0"
    }
  }
}

provider "aws" {
  region = var.aws_region
}

resource "aws_cloudformation_stack" "dash0_integration" {
  name         = "dash0-integration"
  template_url = "https://s3.eu-west-1.amazonaws.com/public-integrations-production.eu-west-1.aws.dash0.com/dash0-customer-integration-cloudformation-v4.yaml"

  parameters = {
    ApiKey                        = var.api_key
    Dataset                       = var.dataset
    EnableMetricsScraping         = var.enable_metrics_scraping
    EnableLambdaIntegration       = var.enable_lambda_integration
    EnableLogGroupInstrumentation = var.enable_log_group_instrumentation
    TechnicalId                   = var.technical_id
    Regions                       = join(",", var.regions)
    Dash0RegionalEndpoint         = var.dash0_regional_endpoint
  }

  # CAPABILITY_NAMED_IAM: the template creates named IAM roles.
  # CAPABILITY_AUTO_EXPAND: the template contains a nested AWS::CloudFormation::StackSet
  # that deploys the per-region resources when EnableLambdaIntegration or
  # EnableLogGroupInstrumentation is enabled.
  capabilities = ["CAPABILITY_NAMED_IAM", "CAPABILITY_AUTO_EXPAND"]
}

output "stack_id" {
  value = aws_cloudformation_stack.dash0_integration.id
}

output "integration_id" {
  description = "The Dash0 AWS integration ID."
  value       = aws_cloudformation_stack.dash0_integration.outputs["IntegrationId"]
}

output "stack_outputs" {
  value = aws_cloudformation_stack.dash0_integration.outputs
}
