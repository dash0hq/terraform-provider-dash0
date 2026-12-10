# About the Dash0 Terraform Provider

The Dash0 Terraform Provider manages Dash0 observability assets — dashboards, alerting rules, saved views, synthetic checks, notification channels, spam filters, time series aggregations, sampling rules, signal-to-metrics rules, telemetry transformation rules, generative AI evaluations, teams, datasets, auth tokens, and AWS metric scrape configurations — as Terraform resources.
It is published on the [Terraform](https://registry.terraform.io/providers/dash0hq/dash0/latest) and [OpenTofu](https://search.opentofu.org/provider/dash0hq/dash0/latest) registries.

## Managed assets

Each Dash0 asset kind is exposed as a Terraform resource whose primary attribute is a YAML document using the same formats exported from the Dash0 UI or the [Dash0 CLI](https://dash0.com/docs/dash0/miscellaneous/tooling/dash0-cli/about).

- [`dash0_dashboard`](resources/dashboard) — Perses dashboards.
- [`dash0_check_rule`](resources/check-rule) — Prometheus-style alerting rules.
- [`dash0_recording_rule`](resources/recording-rule) — Prometheus recording rule groups.
- [`dash0_view`](resources/view) — saved telemetry queries.
- [`dash0_synthetic_check`](resources/synthetic-check) — HTTP-based availability probes.
- [`dash0_notification_channel`](resources/notification-channel) — Slack, email, PagerDuty, Opsgenie, webhook, Microsoft Teams, Discord, and Google Chat destinations.
- [`dash0_spam_filter`](resources/spam-filter) — ingestion-time telemetry filters.
- [`dash0_time_series_aggregation`](resources/time-series-aggregation) — metric rollups that cut cardinality and query cost.
- [`dash0_sampling_rule`](resources/sampling-rule) — trace sampling rules that decide which traces Dash0 keeps.
- [`dash0_signal_to_metrics`](resources/signal-to-metrics) — rules that turn matching spans and logs into metrics at ingestion.
- [`dash0_eval`](resources/eval) — evals that score GenAI spans with an LLM judge.
- [`dash0_telemetry_transformation_rule`](resources/telemetry-transformation-rule) — ordered OTTL transformations of telemetry, with stored OTLP/JSON examples.
- [`dash0_team`](resources/team) — organization-level teams that group members and own assets.
- [`dash0_dataset`](resources/dataset) — organization-level datasets with retention, privacy, and redaction settings.
- [`dash0_auth_token`](resources/auth-token) — organization-level auth tokens for telemetry ingestion and the Dash0 API.
- [`dash0_slo`](resources/slo) — service level objectives defined using [OpenSLO](https://openslo.com) v1 YAML.
- [`dash0_aws_metric_scrape_config`](resources/aws-metric-scrape-config) — the CloudWatch namespaces and metrics Dash0 scrapes for an AWS integration.
- [`dash0_aws_log_group_policy`](resources/aws-log-group-policy) — the tag-based policy that decides which CloudWatch log groups Dash0 forwards for an AWS integration.
- [`dash0_custom_skill`](resources/custom-skill) — organization-level Agent0 custom skills: a `SKILL.md` with its reference files, and who may read or delete them.

Telemetry transformation rules use POST to create a rule with a fresh Terraform origin and PUT to update an existing rule, not to upsert it.
Changing a telemetry transformation rule's dataset replaces it under a new origin.
See the [import guide](guides/import-existing-assets#import-a-telemetry-transformation-rule) for exporting the full rule, including its examples, before adoption.

## Data sources

Data sources read Dash0 assets that Terraform does not manage, so other resources can reference them.

- [`dash0_team`](data-sources/team) — looks up a team by display name or id, for example a team synced from your identity provider, to grant it access to a dataset.

## Actions

Not everything worth doing from Terraform is an asset to reconcile.
Actions are point-in-time operations that hold no state, run only when invoked, and are available from Terraform 1.14 onward.

The following actions allow you to send telemetry to Dash0 about changes you enact via Terraform:

- [`dash0_deployment_event`](actions/deployment-event) — emits a `dash0.deployment` event marking when a service was deployed, so the deployment can be overlaid on charts as a [dashboard annotation](https://dash0.com/docs/dash0/dashboards/add-annotations).
- [`dash0_log_event`](actions/log-event) — sends an arbitrary [log event](https://dash0.com/docs/dash0/telemetry/logging/understand-log-events) via OTLP, mirroring the [`dash0 logs send`](https://dash0.com/docs/dash0/miscellaneous/tooling/dash0-cli/commands#logs-send) CLI command.

Both require the `otlp_url` provider attribute, which addresses the [Dash0 OTLP ingress endpoint](https://app.dash0.com/goto/settings/endpoints?endpoint_type=otlp_http&dataset=default) rather than the API.
Attach an action to a resource with a `lifecycle` `action_trigger` block, or invoke it on its own with `terraform apply -invoke`:

```terraform
action "dash0_deployment_event" "release" {
  config {
    service_name                = "checkout-api"
    service_version             = var.image_tag
    deployment_environment_name = "production"
    deployment_status           = "succeeded"
    dataset                     = "production"
  }
}

resource "kubernetes_deployment" "checkout_api" {
  # ... deployment configuration ...

  lifecycle {
    action_trigger {
      events  = [after_create, after_update]
      actions = [action.dash0_deployment_event.release]
    }
  }
}
```

See [`dash0_deployment_event`](actions/deployment-event) and [`dash0_log_event`](actions/log-event) for the full schema, more `action_trigger` patterns, and the required provider setup.

## Authentication

The provider accepts credentials from three sources, checked in order:

1. Environment variables (`DASH0_API_URL`, `DASH0_AUTH_TOKEN`).
2. Provider-block attributes (`url`, `auth_token`).
3. A named [Dash0 CLI](https://dash0.com/docs/dash0/miscellaneous/tooling/dash0-cli/about) profile — including OAuth-enabled profiles created with `dash0 auth login`, which the provider refreshes automatically before every request.

See [Configuration](configuration) for the full `provider` block schema, the supported environment variables, and end-to-end examples for each authentication source.

## Related tooling

- The [Dash0 Operator for Kubernetes](https://dash0.com/docs/dash0/monitoring/kubernetes/dash0-operator/overview) manages the same assets as `PersesDashboard`, `PrometheusRule`, and Dash0-specific custom resources — the right choice for GitOps flows already anchored on `kubectl apply` and ArgoCD or Flux.
- The [Dash0 CLI](https://dash0.com/docs/dash0/miscellaneous/tooling/dash0-cli/about) scripts the same operations for one-off migrations, batch deployments, or shell-driven automation.
- See [About Managing as Code](https://dash0.com/docs/dash0/miscellaneous/manage-as-code/about-managing-as-code) for a side-by-side of when to pick which.

## Next steps

- **[Quickstart](quickstart)** — a five-minute walkthrough that declares the provider, authenticates, and applies your first `dash0_check_rule`.
- **[Configuration](configuration)** — the full `provider` block schema and environment-variable reference.
- **Resource reference** — the sibling pages under Resources document the schema, example usage, and import syntax of each resource type.
- **[AWS integration via CloudFormation](guides/aws-cloudformation-integration)** — deploy the Dash0 AWS integration alongside your Terraform-managed Dash0 assets.
- **Provider source** — [`github.com/dash0hq/terraform-provider-dash0`](https://github.com/dash0hq/terraform-provider-dash0) for issues, changelog, and contributions.
