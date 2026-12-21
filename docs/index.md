---
layout: ""
page_title: "Provider: Dash0"
description: |-
  The Dash0 provider provides dashboard, check rule and more resources for Dash0.
---

# Dash0 Provider

The Dash0 provider provides dashboard, check rule and more resources for [Dash0](https://dash0.com/).

The changelog for this provider can be found [on GitHub](https://github.com/dash0hq/terraform-provider-dash0/releases).

## Authentication

The Dash0 provider supports three authentication sources.
You can get the authentication credentials through [Dash0's settings screens](https://app.dash0.com/goto/settings/auth-tokens).

Credentials are resolved in this order:

1. The `DASH0_API_URL` and `DASH0_AUTH_TOKEN` environment variables (`DASH0_URL` is accepted as a deprecated fallback for the URL).
2. The `url` and `auth_token` provider attributes.
3. A [dash0 CLI](https://github.com/dash0hq/dash0-cli) profile — the one named by the `profile` provider attribute, or the active profile in the CLI configuration directory if `profile` is unset.

~> **Note:** Support for `dash0_sk_` tokens was added in version [v1.29.0](https://github.com/dash0hq/terraform-provider-dash0/releases/tag/v1.29.0). Earlier versions reject them with an `Invalid Dash0 Auth Token` error, so upgrade the provider if you see this error with a `dash0_sk_` token.

~> **Note:** The OTLP endpoint (`otlp_url` / `DASH0_OTLP_URL` / the profile's `otlpUrl`) follows the same order but resolves independently of the credentials, so a provider configured without it stays valid — only the `dash0_log_event` and `dash0_deployment_event` actions require it.

### Option 1: Environment Variables (Recommended)

```sh
# see https://app.dash0.com/goto/settings/endpoints?endpoint_type=api_http for the exact URL
export DASH0_API_URL="https://api.us-west-2.aws.dash0.com"
export DASH0_AUTH_TOKEN="auth_xxxx"
export DASH0_MAX_RETRIES=3  # optional, default: 3, max: 5

# only needed for the dash0_log_event and dash0_deployment_event actions
# see https://app.dash0.com/goto/settings/endpoints?endpoint_type=otlp_http for the exact URL
export DASH0_OTLP_URL="https://ingress.us-west-2.aws.dash0.com"
```

The following environment variables are supported:

| Variable | Required | Description | Default |
|----------|----------|-------------|---------|
| `DASH0_API_URL` | Yes | The base URL of the Dash0 API (e.g. `https://api.us-west-2.aws.dash0.com`). Find yours on the [API endpoint settings page](https://app.dash0.com/goto/settings/endpoints?endpoint_type=api_http). Overrides the `url` provider attribute. | — |
| `DASH0_URL` | No | Deprecated alias for `DASH0_API_URL`. Used only when `DASH0_API_URL` is not set. | — |
| `DASH0_AUTH_TOKEN` | Yes | The API auth token for Dash0. Use a secret token (`dash0_sk_`, or `auth_` for older tokens) or an OAuth access token (`dash0_at_`). Public tokens (`dash0_pk_`) only send Web SDK data, so the provider rejects them. The provider does not check other prefixes, so future Dash0 token types work without a provider upgrade. Overrides the `auth_token` provider attribute. | — |
| `DASH0_OTLP_URL` | No | The base URL of the Dash0 OTLP/HTTP ingress endpoint (e.g. `https://ingress.us-west-2.aws.dash0.com`). Find yours on the [OTLP endpoint settings page](https://app.dash0.com/goto/settings/endpoints?endpoint_type=otlp_http). Overrides the `otlp_url` provider attribute. Only needed by the `dash0_log_event` and `dash0_deployment_event` actions. | — |
| `DASH0_CONFIG_DIR` | No | Directory containing the dash0 CLI configuration files (`activeProfile`, `profiles.json`). Used when loading credentials from a CLI profile. | `~/.dash0` |
| `DASH0_DATASET` | No | Default dataset used by dataset-scoped resources that omit their own `dataset` attribute. Overrides the `dataset` provider attribute. | `"default"` |
| `DASH0_MAX_RETRIES` | No | Maximum number of retries for failed API requests (0–5). Overrides the `max_retries` provider attribute. | `3` |
| `DASH0_PLAN_DRY_RUN` | No | `true` to have `terraform plan` run a server-side dry run of each planned write. Overrides the `plan_dry_run` provider attribute. | `false` |

### Option 2: Provider Configuration

Alternatively, you can configure the provider directly in the provider block:

```terraform
provider "dash0" {
  url         = "https://api.us-west-2.aws.dash0.com"
  auth_token  = "auth_xxxx"
  max_retries = 3  # optional, default: 3, max: 5
}
```

Environment variables take precedence over provider configuration attributes when both are set.

### Checking writes at plan time

With `plan_dry_run = true` (or `DASH0_PLAN_DRY_RUN=true`), `terraform plan` sends each planned create, update and delete to Dash0 as a dry run: Dash0 runs every check of the write and stores nothing.
A write that Dash0 would reject, for missing permissions, a limit, a validation error or a conflict with a stored asset, fails the plan instead of the apply.
Writes without a server-side dry run are validated locally only, with a warning: `dash0_auth_token`, and the creation of `dash0_dataset` and `dash0_telemetry_transformation_rule`. So is a resource in a dataset Dash0 does not have yet, such as one the same plan creates: Dash0 can check it once the dataset exists.

~> **Note:** With `plan_dry_run`, planning needs a token that can write the planned assets, and makes one API call per changed resource.

### Option 3: dash0 CLI profile

If the [dash0 CLI](https://github.com/dash0hq/dash0-cli) is installed and configured, the provider can load credentials from one of its profiles when neither environment variables nor provider attributes supply them.
By default the active profile is used; the `profile` attribute selects a specific profile by name.

```terraform
terraform {
  required_providers {
    dash0 = {
      source  = "dash0hq/dash0"
      version = "~> 1.6.0"
    }
  }
}

# The `profile` attribute loads credentials from a named dash0 CLI profile
# (configured via `dash0 config profiles create`). Omit it to fall back to the
# CLI's active profile.
provider "dash0" {
  profile = "test1"
}
```

The CLI configuration directory defaults to `~/.dash0`; set `DASH0_CONFIG_DIR` to point at a different location (useful for tests or for sandboxed environments).

#### OAuth-enabled profiles

Profiles authenticated via `dash0 auth login` (OAuth) are supported for every resource and data source.
The provider transparently refreshes the access token when it is close to expiry.
If the refresh token itself has expired or been revoked, the provider emits a clear error asking you to re-authenticate:

```
Error: OAuth re-authentication required

The OAuth session for your dash0 CLI profile has expired.
Run `dash0 auth login` to re-authenticate, then re-run your Terraform command.
```

**Note:** Provider versions before this feature was added reject OAuth-enabled profiles with an `Invalid Dash0 Auth Token` error because they require auth tokens to start with the `auth_` prefix.
OAuth access tokens use the `dash0_at_` prefix instead.
If you see this error, upgrade the provider to the latest version.

**Note:** The `dash0_log_event` and `dash0_deployment_event` actions require a secret token (`dash0_sk_` or `auth_` prefix, from [Dash0 Settings > Auth Tokens](https://app.dash0.com/goto/settings/auth-tokens)) — supplied via `auth_token`, `DASH0_AUTH_TOKEN`, or a non-OAuth profile.
The Dash0 OTLP/HTTP ingress endpoint those actions send to does not accept OAuth access tokens, even though the Dash0 API does, so an OAuth-enabled profile fails those actions with an actionable error.

## Default dataset

Dataset-scoped resources (`dash0_dashboard`, `dash0_check_rule`, `dash0_eval`, `dash0_recording_rule`, `dash0_sampling_rule`, `dash0_signal_to_metrics`, `dash0_slo`, `dash0_spam_filter`, `dash0_synthetic_check`, `dash0_telemetry_transformation_rule`, `dash0_time_series_aggregation`, `dash0_view`) accept an optional `dataset` attribute.
When a resource omits it, the resource inherits a provider-level default resolved in this order:

1. The `DASH0_DATASET` environment variable.
2. The `dataset` provider attribute.
3. The dataset configured on the resolved dash0 CLI profile.
4. `"default"`.

```terraform
terraform {
  required_providers {
    dash0 = {
      source  = "dash0hq/dash0"
      version = "~> 1.6.0"
    }
  }
}

# The `dataset` attribute sets the default dataset for resources that omit
# their own `dataset` attribute. DASH0_DATASET and the dash0 CLI profile's
# dataset are consulted first; see the "Default dataset" section for the full
# precedence order.
provider "dash0" {
  dataset = "production"
}

resource "dash0_dashboard" "checkout" {
  # No dataset needed -- inherits "production" from the provider block.
  dashboard_yaml = file("checkout.yaml")
}

resource "dash0_dashboard" "staging_canary" {
  dataset        = "staging" # Still overridable per resource.
  dashboard_yaml = file("canary.yaml")
}
```

~> **Note:** A resource's inherited dataset is resolved once, at create time, and pinned into state. Changing the provider-level `dataset` afterward does not move existing resources. To move a resource, set its own `dataset` attribute, which forces the resource to be recreated as it always does.

## Examples

### Creating a Dash0 provider

#### Using Environment Variables

```terraform
terraform {
  required_providers {
    dash0 = {
      source  = "dash0hq/dash0"
      version = "~> 1.6.0"
    }
  }
}

provider "dash0" {
  # Configuration will be read from environment variables:
  # DASH0_API_URL (or DASH0_URL as fallback) and DASH0_AUTH_TOKEN
}
```

#### Using Provider Configuration

```terraform
terraform {
  required_providers {
    dash0 = {
      source  = "dash0hq/dash0"
      version = "~> 1.6.0"
    }
  }
}

provider "dash0" {
  url        = "https://api.us-west-2.aws.dash0.com"
  auth_token = "auth_xxxx"
}
```

### Managing a Dashboard

```terraform
resource "dash0_dashboard" "my_dashboard" {
  dataset        = "default"
  dashboard_yaml = file("${path.module}/dashboard.yaml")
}
```

### Managing a Synthetic Check

```terraform
resource "dash0_synthetic_check" "my_check" {
  dataset              = "default"
  synthetic_check_yaml = file("${path.module}/synthetic_check.yaml")
}

# Creating notification channels with `for_each`, and linking one of them
# from a synthetic check.
#
# `dash0_notification_channel` exposes a computed `id` attribute (the
# server-assigned UUID, resolved by the provider after creation). The
# synthetic check references that id in `spec.notifications.channels`,
# which requires raw UUIDs rather than the `tf_`-prefixed origin.
resource "dash0_notification_channel" "team_oncall" {
  for_each = {
    backend  = "backend-oncall@example.com"
    frontend = "frontend-oncall@example.com"
    sre      = "sre-oncall@example.com"
  }

  notification_channel_yaml = <<-YAML
kind: Dash0NotificationChannel
metadata:
  name: ${each.key} on-call
spec:
  type: email_v2
  config:
    recipients:
      - ${each.value}
    plaintext: false
  frequency: 10m
YAML
}

resource "dash0_synthetic_check" "checkout_api" {
  dataset = "default"

  synthetic_check_yaml = <<-YAML
kind: Dash0SyntheticCheck
metadata:
  name: checkout-api
spec:
  enabled: true
  notifications:
    channels:
      - ${dash0_notification_channel.team_oncall["sre"].id}
  plugin:
    display:
      name: checkout-api
    kind: http
    spec:
      assertions:
        criticalAssertions:
          - kind: status_code
            spec:
              value: "200"
              operator: is
      request:
        method: get
        url: https://api.example.com/health
        queryParameters: []
        headers: []
        redirects: follow
        tls:
          allowInsecure: false
        tracing:
          addTracingHeaders: true
  retries:
    kind: fixed
    spec:
      attempts: 3
      delay: 1s
  schedule:
    interval: 1m
    locations:
      - de-frankfurt
      - us-oregon
    strategy: all_locations
YAML
}
```

### Managing a View

```terraform
resource "dash0_view" "my_check" {
  dataset   = "default"
  view_yaml = file("${path.module}/view.yaml")
}
```

### Managing a Check Rule

```terraform
resource "dash0_check_rule" "adservice_error_rate" {
  dataset = "production"

  # Currently only one group incl. one rule is supported
  check_rule_yaml = <<-EOF
apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: adservice
spec:
  groups:
    - name: Alerting
      interval: 1m0s
      rules:
        - alert: adservice
          expr: (sum by (service_namespace, service_name) (increase({otel_metric_name = "dash0.spans", service_name = "adservice", service_namespace = "opentelemetry-demo", dash0_operation_name != "", otel_span_status_code = "ERROR"}[5m]))) / (sum by (service_namespace, service_name) (increase({otel_metric_name = "dash0.spans", service_name = "adservice", service_namespace = "opentelemetry-demo", dash0_operation_name != ""}[5m])) > 0)*100 > $__threshold
          for: 0s
          keep_firing_for: 0s
          annotations:
            summary: 'High error percentage for adservice: {{$value|printf "%.2f"}}%'
            description: 'High error percentage for adservice: {{$value|printf "%.2f"}}%'
            dash0-threshold-critical: "40"
            dash0-threshold-degraded: "35"
            dash0-enabled: true
          labels: {}
EOF
}

# Fanning out check rules with `for_each` and routing each rule's alerts to one
# or more notification channels through the `dash0.com/notification-channel-ids`
# annotation. The annotation takes a comma-separated list of channel UUIDs —
# the `id` attribute on `dash0_notification_channel`, not the `origin`.
resource "dash0_notification_channel" "team_oncall" {
  for_each = {
    backend  = "backend-oncall@example.com"
    frontend = "frontend-oncall@example.com"
    sre      = "sre-oncall@example.com"
  }

  notification_channel_yaml = <<-YAML
kind: Dash0NotificationChannel
metadata:
  name: ${each.key} on-call
spec:
  type: email_v2
  config:
    recipients:
      - ${each.value}
    plaintext: false
  frequency: 10m
YAML
}

locals {
  service_check_rules = {
    backend-api = {
      service  = "backend-api"
      channels = ["backend", "sre"]
    }
    frontend-web = {
      service  = "frontend-web"
      channels = ["frontend"]
    }
    checkout = {
      service  = "checkout"
      channels = ["backend", "sre"]
    }
  }
}

resource "dash0_check_rule" "service_error_rate" {
  for_each = local.service_check_rules

  dataset = "production"

  check_rule_yaml = <<-EOF
apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: ${each.key}-error-rate
  annotations:
    dash0.com/notification-channel-ids: ${join(",", [for c in each.value.channels : dash0_notification_channel.team_oncall[c].id])}
spec:
  groups:
    - name: Alerting
      interval: 1m0s
      rules:
        - alert: ${each.value.service}-error-rate
          expr: (sum by (service_name) (increase({otel_metric_name = "dash0.spans", service_name = "${each.value.service}", otel_span_status_code = "ERROR"}[5m]))) / (sum by (service_name) (increase({otel_metric_name = "dash0.spans", service_name = "${each.value.service}"}[5m])) > 0)*100 > $__threshold
          for: 0s
          keep_firing_for: 0s
          annotations:
            summary: 'High error percentage for ${each.value.service}: {{$value|printf "%.2f"}}%'
            dash0-threshold-critical: "40"
            dash0-threshold-degraded: "35"
            dash0-enabled: true
          labels: {}
EOF
}
```

### Managing Notification Channels

```terraform
# Slack webhook notification channel
resource "dash0_notification_channel" "slack_webhook" {
  notification_channel_yaml = <<-YAML
kind: Dash0NotificationChannel
metadata:
  name: Slack Alerts
spec:
  type: slack
  config:
    webhookURL: "https://hooks.slack.com/services/T00000000/B00000000/XXXXXXXXXXXXXXXXXXXXXXXX"
    channel: "#alerts"
  frequency: 10m
YAML
}

# Slack Bot notification channel
#
# Prerequisites:
#   1. Install the Dash0 Slack App via the Dash0 UI (Settings > Notification
#      Channels > Add Notification Channel > Slack Bot > Authorize). This is a
#      one-time operation per Slack workspace.
#   2. Invite the bot to the target channel: /invite @Dash0
#   3. The Dash0 bot must be explicitly added to each Slack channel it will post to.
#      In Slack, open the target channel and run `/invite @Dash0`. Repeat this for every channel
#      you want to receive notifications in.
resource "dash0_notification_channel" "slack_bot" {
  notification_channel_yaml = <<-YAML
kind: Dash0NotificationChannel
metadata:
  name: Slack Bot Alerts
spec:
  type: slack_bot
  config:
    teamId: "T012345"
    channel: "#alerts"
  frequency: 10m
YAML
}

# Email notification channel
resource "dash0_notification_channel" "email" {
  notification_channel_yaml = <<-YAML
kind: Dash0NotificationChannel
metadata:
  name: Email Alerts
spec:
  type: email_v2
  config:
    recipients:
      - oncall@example.com
      - sre-team@example.com
    plaintext: false
  frequency: 10m
YAML
}

# PagerDuty notification channel
resource "dash0_notification_channel" "pagerduty" {
  notification_channel_yaml = <<-YAML
kind: Dash0NotificationChannel
metadata:
  name: PagerDuty Incidents
spec:
  type: pagerduty
  config:
    key: "my-pagerduty-integration-key"
    url: "https://events.pagerduty.com/v2/enqueue"
  frequency: 10m
YAML
}

# OpsGenie notification channel
resource "dash0_notification_channel" "opsgenie" {
  notification_channel_yaml = <<-YAML
kind: Dash0NotificationChannel
metadata:
  name: Opsgenie Alerts
spec:
  type: opsgenie
  config:
    apiKey: "my-opsgenie-api-key"
    instance: us
  frequency: 10m
YAML
}

# Generic webhook notification channel
resource "dash0_notification_channel" "webhook" {
  notification_channel_yaml = <<-YAML
kind: Dash0NotificationChannel
metadata:
  name: Webhook Alerts
spec:
  type: webhook
  config:
    url: "https://example.com/webhook/alerts"
  frequency: 10m
YAML
}

# Microsoft Teams notification channel
resource "dash0_notification_channel" "teams" {
  notification_channel_yaml = <<-YAML
kind: Dash0NotificationChannel
metadata:
  name: Microsoft Teams Alerts
spec:
  type: teams_webhook
  config:
    url: "https://example.webhook.office.com/webhookb2/..."
  frequency: 10m
YAML
}

# Discord notification channel
resource "dash0_notification_channel" "discord" {
  notification_channel_yaml = <<-YAML
kind: Dash0NotificationChannel
metadata:
  name: Discord Alerts
spec:
  type: discord_webhook
  config:
    url: "https://discord.com/api/webhooks/..."
  frequency: 10m
YAML
}

# Google Chat notification channel
resource "dash0_notification_channel" "google_chat" {
  notification_channel_yaml = <<-YAML
kind: Dash0NotificationChannel
metadata:
  name: Google Chat Alerts
spec:
  type: google_chat_webhook
  config:
    url: "https://chat.googleapis.com/v1/spaces/.../messages?key=..."
  frequency: 10m
YAML
}

# Webhook notification channel with routing rules
#
# Routing rules control which alerts are delivered to this channel.
# Each top-level list item is an OR group; conditions within a group are ANDed.
# In this example, notifications are sent when:
#   (team.name = "sre" AND deployment.environment.name = "production")
#   OR (service.severity = "critical")
#
# Note: `routing` also has an API-managed `assets` sibling — the Dash0 API populates it as a
# back-reference when a check rule or synthetic check binds to the channel, and discards any
# value supplied on write (the provider warns if you set it). Bind a check rule via its
# `dash0.com/notification-channel-ids` annotation, or a synthetic check via its
# `spec.notifications.channels`.
resource "dash0_notification_channel" "webhook_with_routing" {
  notification_channel_yaml = <<-YAML
kind: Dash0NotificationChannel
metadata:
  name: Production Alerts (Webhook with Routing)
spec:
  type: webhook
  config:
    url: "https://example.com/webhook/production-alerts"
  frequency: 5m
  routing:
    filters:
      - - key: team.name
          operator: is
          value: sre
        - key: deployment.environment.name
          operator: is
          value: production
      - - key: service.severity
          operator: is
          value: critical
YAML
}

# You can also load the YAML definition from a file:
#
# resource "dash0_notification_channel" "from_file" {
#   notification_channel_yaml = file("${path.module}/notification_channel.yaml")
# }
```

## AWS Integration with Dash0

To deploy the Dash0 AWS integration via CloudFormation, see the [AWS Integration via CloudFormation](guides/aws_cloudformation_integration) guide.