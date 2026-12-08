variable "aws_region" {
  type        = string
  description = "The AWS region to deploy the CloudFormation stack in."
  default     = "eu-west-1"
}

variable "api_key" {
  type        = string
  sensitive   = true
  description = "The Dash0 API key (auth token) for the integration."
}

variable "dataset" {
  type        = string
  description = "The Dash0 dataset to send data to."
  default     = "default"
}

variable "enable_metrics_scraping" {
  type        = string
  description = "Whether to let Dash0 read CloudWatch metrics and resource tags in the selected regions. Must be \"true\" or \"false\"."
  default     = "true"
}

variable "enable_lambda_integration" {
  type        = string
  description = "Whether to enable the Lambda instrumentation role, Lambda metrics streaming, and lifecycle event forwarding (UpdateFunctionConfiguration, DeleteFunction) to Dash0 via EventBridge. Requires a CloudTrail trail logging management events in the selected regions. Must be \"true\" or \"false\"."
  default     = "true"
}

variable "enable_log_group_instrumentation" {
  type        = string
  description = "Whether to let Dash0 manage CloudWatch Logs subscription filters in the selected regions, using a per-region logs Firehose. Enabling it does not forward logs: select log groups in the integration's Logs tab. Must be \"true\" or \"false\"."
  default     = "true"
}

variable "technical_id" {
  type        = string
  description = "Optional external ID for securing IAM role assumption. When empty, the template uses the CloudFormation stack ID automatically."
  default     = ""
}

variable "regions" {
  type        = list(string)
  description = "AWS regions in which to enable AWS/Lambda metrics streaming (and Lambda lifecycle event forwarding when enabled). The list is joined into a comma-separated string for CloudFormation."
  default     = ["eu-west-1"]
}

variable "dash0_regional_endpoint" {
  type        = string
  description = "Regional Dash0 ingress endpoint base URL for your organization. Find it in the Dash0 UI under Settings > Endpoints > AWS CloudWatch Metrics (for example https://ingress.eu-west-1.aws.dash0.com). Provide only the base URL; the template appends the required paths internally."
}
