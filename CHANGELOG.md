# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/).

<!-- next version -->

## 1.31.0


### Enhancements


- `provider`: `plan_dry_run` has `terraform plan` check each planned write with a Dash0 server-side dry run. (#250)
  Set `plan_dry_run = true` on the provider, or `DASH0_PLAN_DRY_RUN=true`, and each planned create, update and delete is sent to Dash0 as a dry run: Dash0 runs every check of the write and stores nothing, so a rejected write fails the plan instead of the apply.
  Auth tokens, and the creation of datasets and telemetry transformation rules, have no server-side dry run and are not checked.
  


### Bug Fixes


- `docs`: Sampling rule and time series aggregation docs now name the auth token actions they need (`*` to write, `*:read` or `*` to read) instead of an admin role. (#251)

## 1.30.0


### Enhancements


- `slos`: `dash0_slo` now plans and applies changes to the `dash0.com/enable-default-check-rules` annotation, which turns the SLO's built-in burn-rate check rule on or off. (#247)
  Set the annotation to `"true"` or `"false"`. The provider compares it as written, so adding it with `"true"` is a change.
  Without the annotation, a new SLO gets the check rule and an update keeps the current state.
  The server-managed `dash0.com/built-in-alert-enabled` and `dash0.com/window-start` annotations still cause no diff.
  


### Bug Fixes


- `auth_tokens`: `dash0_auth_token` no longer shows a permanent diff when `auth_token_yaml` sets `spec.kind: secret`, for example after an import from YAML exported with the API. (#249)
  Bump dash0-api-client-go to v1.45.0, which keeps `spec.kind` when it reads an auth token.
  When `auth_token_yaml` omits `spec.kind`, the `secret` value that Dash0 returns causes no diff.
  When `auth_token_yaml` sets a `spec.kind` that differs from the token in Dash0, the plan still shows the diff.
  

## 1.29.0


### Enhancements


- `provider`: The provider accepts the new `dash0_sk_` secret auth tokens, as well as `auth_` and `dash0_at_` tokens. (#246)
  Provider versions before v1.29.0 reject `dash0_sk_` tokens with an `Invalid Dash0 Auth Token` error.
  The provider rejects the new `dash0_pk_` public tokens with a clear error, because they only send Web SDK data and the Dash0 API rejects them.
  A token with surrounding whitespace or a leading `Bearer ` is also reported as `Invalid Dash0 Auth Token`, and the error names where the token came from.
  The provider no longer checks other token prefixes, so future Dash0 token types work without a provider upgrade.
  

## 1.28.0


### Breaking Changes


- `check_rules`: `dash0_check_rule` keeps a threshold of `0` on read, plan and update, so the first plan after upgrading shows a diff for a rule whose threshold in Dash0 is `0` but whose YAML has no threshold annotation. (#224) (#224)
  To keep a clean plan, add the annotation with the value from Dash0, for example `dash0-threshold-critical: "0"`, before you apply.
  Applying the diff without it fails with a 400 when the expression uses `$__threshold`, and otherwise removes the threshold from Dash0.
  Before, the provider dropped a zero threshold on read and in plans, so a rule whose expression uses `$__threshold` failed its next update with a 400, and adding, removing or moving a zero threshold between critical and degraded never showed in the plan.
  


### Enhancements


- `slos`: `dash0_slo` documents threshold SLOs, which use a `thresholdMetric` indicator with `Timeslices` budgeting and set `op` and `value` on the objective. (#244)
  The resource documentation has an example.
  Tests now check that `terraform plan` shows no changes after an apply or an import of such an SLO, and shows a change when `op` or `value` changes.
  


### Bug Fixes


- `datasets`: `dash0_dataset` keeps `spec.retention.sessionReplays` on read and write, and a dataset YAML that omits it no longer shows a diff for the value Dash0 fills in. (#245) (#245)

## 1.27.0


### New Components


- `aws_log_group_policies`: The new `dash0_aws_log_group_policy` resource manages the tag-based policy that decides which CloudWatch log groups Dash0 forwards for an AWS integration. (#231)
  Each AWS integration has one policy, addressed by the integration id; import it with `terraform import dash0_aws_log_group_policy.<name> <integration-id>`.
  Terraform writes the whole policy without a revision check, so the last writer wins and changes made in the Dash0 UI are overwritten.
  Destroying the resource keeps the matched log groups forwarding unless `deletion_disposition` is set to `remove`.
  

## 1.26.0


### Enhancements


- `time_series_aggregations`: `dash0_time_series_aggregation` supports entity-based attribute modifications and `gaugeAggregation`, and `dash0_signal_to_metrics` supports `gaugeAggregation` for gauge outputs. (#236)
  `spec.attributeModifications[]` accepts `keep_entity` and `drop_entity` with `spec.attributeModifications[].spec.entities`, such as `k8s.pod` or `k8s.deployment`.
  `keep_attributes` and `drop_attributes` accept `spec.attributeModifications[].spec.context: resource`; when `context` is omitted, a modification applies to all three contexts (`resource`, `scope` and `datapoint`).
  `spec.gaugeAggregation` on time series aggregations and `spec.output.gaugeAggregation` on signal-to-metrics rules set how gauges are merged: `avg`, `sum`, `min`, `max` or `last`.
  `last` is the default and an omitted field shows no change in the plan.
  

## 1.25.0


### New Components


- `telemetry_transformation_rules`: Manage telemetry transformation rules with `dash0_telemetry_transformation_rule`. (#213)
  Declare ordered OTTL transformations and stored OTLP/JSON examples in YAML, or import an existing rule with its dataset and origin or ID.
  Set `spec.enabled` explicitly. Changing the dataset replaces the rule with a fresh Terraform origin.
  


### Enhancements


- `docs`: The AWS CloudFormation integration guide and example now deploy the v4 template, the one the Dash0 Connect AWS wizard launches, and pass its new `EnableLogGroupInstrumentation` parameter. (#232)
  v4 has the same outputs as v3. `EnableLogGroupInstrumentation` defaults to `"true"`; set it to `"false"` when moving an existing stack from v3 to keep its previous resources.
  

- `check_rules`: The `dash0_check_rule` documentation describes the `dash0.com/on-no-data` annotation, which makes a check rule report a degraded or critical failed check when its query returns no data. (#225)
  Set it under `metadata.annotations` to apply it to the rule of the document, or under the rule's own `annotations`; the rule's value wins when both are set.
  

- `datasets`: `dash0_dataset` grants accept the view, edit and maintain permission levels without drift. (#235)
  Set `actions` to `[dataset:read]`, `[dataset:read, dataset:write]` or `[dataset:read, dataset:write, dataset:delete]`.
  Dash0 stores each level as its full set of actions, and the plan shows no change for it.
  Other lists of actions still compare as written and cannot include `dataset:write`.
  

- `docs`: The `dash0_auth_token` docs list the `ingest:session-replays` action and explain that session replays also need the `sessionReplays` signal type on a token with restricted signals. (#216)

## 1.24.0


### New Components


- `evals`: `dash0_eval` manages generative AI evaluations (evals), which use an LLM judge to score GenAI spans. (#218)
  Changing `metadata.name` or the kind of `spec.judge.output` replaces the eval. Existing evals can be imported with `dataset,identifier`.
  

- `teams`: Add the `dash0_team` data source to look up a team by display name or id. (#214)
  Use it to reference a team that Terraform does not manage, such as a team synced from your identity provider, for example as the `teamId` of a grant in a `dash0_dataset`.
  The lookup fails when no team or more than one team has the display name. Look the team up by id in that case.
  


### Enhancements


- `aws_metric_scrape_config`: Document how to connect a CloudFormation-deployed AWS integration to its Terraform metric scrape configuration using the IntegrationId stack output. (#200)

## 1.23.0


### Breaking Changes


- `sampling_rules`: `dash0_sampling_rule` compares `metadata.labels.custom`, so the first apply after upgrading removes custom labels that were added outside Terraform. (#211)
  To keep such labels, add them to the YAML before you apply.
  Before, the provider ignored all of `metadata.labels`, so a change to the custom labels alone produced an empty plan and never reached Dash0.
  The plan now shows that change, and reports a custom label changed outside Terraform as drift.
  If your YAML declares custom labels that never reached Dash0, the first plan after upgrading applies them.
  The warning about `metadata.labels.custom` is gone.
  

- `time_series_aggregations`: `dash0_time_series_aggregation` compares `metadata.labels.custom`, so the first apply after upgrading removes custom labels that were added outside Terraform. (#211)
  To keep such labels, add them to the YAML before you apply.
  Before, the provider ignored all of `metadata.labels`, so a change to the custom labels alone produced an empty plan and never reached Dash0.
  The plan now shows that change, and reports a custom label changed outside Terraform as drift.
  If your YAML declares custom labels that never reached Dash0, the first plan after upgrading applies them.
  The warning about `metadata.labels.custom` is gone.
  

- `spam_filters`: `dash0_spam_filter` treats a filter that omits the `dash0.com/enabled` annotation as enabled, so the first apply after upgrading switches back on any filter that was disabled in the Dash0 UI. (#206)
  A re-enabled filter starts dropping the telemetry it matches again.
  To keep a filter disabled, set `dash0.com/enabled: "false"` in its YAML before you apply.
  The resource can now switch a filter off and on through this annotation, and reports a filter disabled outside Terraform as drift.
  Before, changing `dash0.com/enabled` from `"true"` to `"false"` produced an empty plan, so a filter could not be disabled after it was created.
  


### New Components


- `custom_skills`: Add the `dash0_custom_skill` resource to manage Agent0 custom skills as code. (#201)
  The resource takes a full `Dash0Skill` document: the skill's files, led by a `SKILL.md`, and optionally `spec.permissions`.
  Skills managed by Terraform accept read and delete grants only, and can be imported by origin or, for skills created in the Dash0 UI, by id.
  

- `signal_to_metrics`: `dash0_signal_to_metrics` manages the rules that turn matching spans and logs into metrics at ingestion. (#203)
  The YAML must set `spec.enabled` to `true` or `false`. Existing rules can be imported with `dataset,identifier`.
  The `dash0.com/folder-path` and `dash0.com/sharing` annotations are supported. Other labels and annotations, such as `metadata.labels.custom`, are rejected, because Dash0 would drop them.


### Enhancements


- `docs`: The provider's `dataset` attribute documentation lists SLOs and time series aggregations among the resources that use the default dataset. (#208)

- `spam_filters`: `dash0_spam_filter` checks `spam_filter_yaml` at plan time: it warns that `metadata.labels.custom` is not covered by drift detection, and rejects a `dash0.com/enabled` value other than the quoted strings `"true"` or `"false"`. (#206)
  An unquoted `dash0.com/enabled: false` used to fail on apply with a JSON decoding error.
  The resource documentation now lists the `profile_sample` signal type and states that a `v1alpha1` `contexts` list holds exactly one signal type.
  


### Bug Fixes


- `datasets`: `dash0_dataset` keeps `spec.privacy.redaction.genAi.conversationName` instead of dropping it on read and write. (#207)
  A dataset document copied from the API, which now carries this setting, no longer shows a change on every plan.
  

## 1.22.0


### New Components


- `aws_metric_scrape_configs`: `dash0_aws_metric_scrape_config` resource to manage which CloudWatch namespaces and metrics Dash0 scrapes for an AWS integration. (#200)
  Each AWS integration has one scrape configuration, addressed by the integration id; import it with `terraform import dash0_aws_metric_scrape_config.<name> <integration-id>`.
  Destroying the resource clears the configuration and keeps the integration.
  

- `sampling_rules`: `dash0_sampling_rule` manages the trace sampling rules that decide which traces Dash0 keeps. (#202)
  The YAML must set `spec.enabled` to `true` or `false`. Existing rules can be imported with `dataset,identifier`.
  


### Bug Fixes


- `time_series_aggregations`: A bare `enabled:` in `spec` no longer creates a disabled aggregation with a clean plan. `spec.enabled` must be `true` or `false`. (#202)
  A configuration with a bare `enabled:` now fails at plan time. Set `spec.enabled: true` or `spec.enabled: false` instead.
  Values such as `yes` or `"true"` used to fail at apply time and now fail at plan time.
  

## 1.21.0


### Breaking Changes


- `docs`: The AWS CloudFormation integration guide and example now deploy the v3 template. `ResourcesInstrumentation` and `CollectLambdaLifecycleEvents` are replaced by `EnableLambdaIntegration` (which now also controls Lambda lifecycle events) and the new `EnableMetricsScraping` parameter. (#194)


### Enhancements


- `datasets`: `dash0_dataset` no longer requires a slug. Set it in `spec.slug` or `metadata.labels["dash0.com/id"]`, or omit it and Dash0 derives it from `metadata.name`. (#198)
  Without a slug, `id` is known after apply and a later name change updates the dataset in place.
  

- `datasets`: `dash0_dataset` now manages `spec.permissions`: grants in `dataset_yaml` are applied on create and update, and changes made outside Terraform show as drift. (#195)
  Omitting `spec.permissions` leaves the grants unchanged, as before.
  A grant with `dataset:write` now fails at plan time.
  An empty list does not remove grants yet.
  

- `docs`: The `dash0_auth_token` docs list the valid actions and explain how to rotate a token without downtime. The `dash0_auth_token` and `dash0_dataset` docs explain what happens when you remove a field from the YAML. (#196)


### Bug Fixes


- `provider`: Bump dash0-api-client-go to v1.26.0, so dataset and auth token list and read operations work against the current Dash0 API, which now returns list responses as a plain array. (#197)

- `datasets`: `dash0_dataset` no longer shows permanent drift when `dataset_yaml` carries a `spec.slug` field (for example when hand-authored or exported via the raw API). `spec.slug` mirrors `metadata.labels["dash0.com/id"]` and is now ignored for drift detection. (#194)

- `check_rules`: Keep unquoted `y`, `n`, `yes`, `no`, `on`, and `off` label and annotation keys as strings, so a label `y: a` is no longer sent as `"true": a`. (#186)

- `slos`: `dash0_slo` now detects changes to an SLO's labels and annotations in plans and during refresh (#184)
  Before, editing only the `dash0.com/display-name`, `dash0.com/enabled` or `dash0.com/folder-path`
  annotation, or a user-defined label or annotation, planned as "No changes", so the edit never reached
  Dash0. Changes made outside Terraform, for example in the Dash0 UI, never showed up as drift either.
  Server-managed keys such as `dash0.com/id`, `dash0.com/version` and `dash0.com/created-at` are still
  ignored, and a missing `dash0.com/enabled` annotation still counts as `"true"`.
  After you upgrade, the first plan can show an update for SLOs whose metadata in Dash0 differs from your
  configuration. Applying it sets the metadata in Dash0 to the values in your configuration.
  

## 1.20.0


### New Components


- `auth_tokens`: Add the `dash0_auth_token` resource to manage Dash0 auth tokens, with the secret exposed in the sensitive `token` attribute. (#191)
  Managing auth tokens requires an admin user or an auth token with the `*` action and no restriction. The secret is stored in the Terraform state in plain text and cannot change; rotate it with `terraform apply -replace`. Dash0 refuses to delete the last auth token of an organization.

- `datasets`: Add the `dash0_dataset` resource to manage Dash0 datasets: retention, privacy, redaction, and semantic convention upgrades. (#171)
  Destroying a dataset soft-deletes it. Dashboards, views, check rules, synthetic checks, recording rules, SLOs and time series aggregations are kept for 30 days; applying the same slug within that time restores them. Spam filters are not restored. Telemetry is removed as its retention expires.


### Bug Fixes


- `provider`: Remove dashboards, views, SLOs, synthetic checks, recording rules, check rules and notification channels from state when they no longer exist remotely, instead of failing `terraform plan` with a 404. (#189)
  Soft-deleted dashboards, views, SLOs, synthetic checks and recording rules are removed too. The next plan proposes to re-create the asset.

## 1.19.0


### Bug Fixes


- `actions`: `dash0_deployment_event` now sends `vcs.repository.url.full`, `vcs.ref.head.revision`, and `vcs.ref.head.name` as log record attributes instead of resource attributes, matching the dash0 CLI's `send-log-event` action. (#181)

## 1.18.0


### New Components


- `time_series_aggregations`: Add the `dash0_time_series_aggregation` resource for managing metric rollups as code (#176)
  Time series aggregations pre-aggregate raw metric data points, cutting cardinality and query cost.
  The resource takes the aggregation definition as YAML, supports the full CRUD lifecycle and
  `terraform import` with a `dataset,origin` identifier, and mirrors the Dash0 CLI's behavior.
  Every time series aggregation API call requires the organization-admin role. `spec.enabled` must be
  declared explicitly: the provider always sends a value for it, so an omitted field would silently
  create a disabled aggregation and later switch off one enabled outside Terraform.
  


### Bug Fixes


- `provider`: Stop claiming a write succeeded when the id/URL resolution warning is raised during a refresh or import (#176)
  The warning is raised whenever the id and URL cannot be resolved, which includes
  `terraform plan` refreshes and `terraform import`, not only writes. It nonetheless
  read "was saved successfully", which is false on those paths. The text is now
  operation-neutral and states that the affected attributes are left null.
  

## 1.17.0


### New Components


- `slos`: Add a new `dash0_slo` resource for managing Dash0 Service Level Objectives (SLOs) as code. (#140)
  SLOs are defined as OpenSLO v1 documents (`apiVersion: openslo.com/v1`, `kind: SLO`) supplied through the
  `slo_yaml` content attribute. The resource is dataset-scoped, exposes a computed `url` deep link into
  the Dash0 web app, and supports `terraform import` via a `dataset,origin` identifier. The feature is
  Private BETA and supports a constrained subset of OpenSLO: a single objective, an inline `ratioMetric`
  indicator, `Occurrences` budgeting, and a rolling 28d window.
  


### Enhancements


- `provider`: Add a provider-level `dataset` default and make the per-resource `dataset` attribute optional on dashboards, check rules, recording rules, spam filters, synthetic checks, and views (#158)
  The default resolves from the `DASH0_DATASET` environment variable, then the provider's `dataset`
  attribute, then the dash0 CLI profile's dataset, then "default". Existing configurations that set
  `dataset` explicitly on every resource keep working unchanged.
  

## 1.16.1


### Bug Fixes


- `spam_filters`: Treat a 404 from `Read` as the spam filter no longer existing, removing it from state instead of failing `plan`/`apply`. (#164)

- `spam_filters`: Fix `dash0_spam_filter` create/update/delete calls to the same dataset failing with an unretried 409 dataset version conflict when a single `terraform apply` changes more than one spam filter at once. (#165)
  Terraform's default parallelism issues concurrent Create/Update/Delete calls for spam filters in the same
  dataset, racing the dataset's optimistic-concurrency version. The provider now serializes spam filter writes
  per dataset so the race never reaches the API, instead of surfacing the conflict as an unretried error.
  The serialization covers every provider instance in a run, so aliased provider blocks writing the same
  dataset are serialized against each other too. Writers outside the Terraform process — a concurrent
  apply, the Dash0 web app, the CLI, or the Operator — are still able to race the dataset version.
  

## 1.16.0


### New Components


- `actions`: Add the `dash0_deployment_event` and `dash0_log_event` actions for emitting deployment markers and arbitrary log events from Terraform (#157)
  `dash0_deployment_event` emits a `dash0.deployment` event so a deploy driven by `terraform apply`
  shows up as a dashboard annotation; `dash0_log_event` is its general-purpose counterpart, mirroring
  the `dash0 logs send` CLI command. Attach either to a resource with a `lifecycle` `action_trigger`
  block, or invoke it standalone with `terraform apply -invoke`. Actions require Terraform 1.14 or
  later; the provider is unaffected on older versions.
  
  Both need the new optional `otlp_url` provider attribute (or the `DASH0_OTLP_URL` environment
  variable, or a dash0 CLI profile's `otlpUrl`), which addresses the Dash0 OTLP ingress endpoint
  rather than the API. Resources are unaffected and continue to work without it.
  
  Delivery failures (the event was well-formed but Dash0 could not be reached) are reported as
  warnings rather than errors by default, so a transient ingestion problem cannot fail an apply or
  block a resource an action is attached to. Set `fail_on_error = true` to opt into treating them as
  errors. Configuration mistakes (missing `otlp_url`, an OAuth-enabled profile — the Dash0 OTLP
  ingress endpoint does not accept OAuth access tokens even though the API does — an empty `body`, or
  malformed `trace_id`/`span_id`) always fail regardless of `fail_on_error`, since none of them
  survive a retry.
  


### Enhancements


- `notification_channels`: Document that `spec.routing.assets` is a read-only, server-derived back-reference in the routing example and the import guide (#128)
  The Dash0 API populates `spec.routing.assets` when a check rule or synthetic check binds to the
  channel and discards any value supplied on write; the provider already warns when it is set and
  excludes it from drift comparison. The routing example and the import guide now say so explicitly.
  


### Bug Fixes


- `check_rules`: Merge a `check_rule_yaml` document's top-level `metadata.annotations` into the rule's own annotations, matching the Dash0 Kubernetes operator and CLI (#153)
  Previously a setting defined once at the top level of a PrometheusRule document was dropped
  rather than applied, so `dash0.com/notification-channel-ids` set there never reached the check
  rule and notification routing did not happen. A rule's own annotations still take precedence
  when the same key is set in both places. The example in
  `examples/resources/dash0_check_rule/resource.tf` has used a top-level annotation since before
  this fix, so configurations copied from it were affected.
  

- `provider`: Refresh OAuth access tokens throughout a plan or apply, and fix named OAuth profiles never refreshing (#161)
  Credentials from an OAuth-enabled Dash0 CLI profile were captured once, when the provider
  was configured, then reused for the rest of the run. A Dash0 OAuth access token lasts 15
  minutes, so a plan or apply over a large configuration failed with 401 partway through. The
  token is now refreshed as needed for the whole run, which is what the documentation already
  described.
  
  A named profile, `provider "dash0" { profile = "production" }`, had it worse: it was never
  refreshed, so it failed as soon as the stored token was over 15 minutes old. Only the active
  profile was refreshed, and only at configure time. Named profiles now behave the same.
  
  Static credentials from `DASH0_AUTH_TOKEN` or the `auth_token` attribute are unaffected.
  

## 1.15.0


### New Components


- `teams`: Add team resource for managing teams and membership as code (#133)
  New `dash0_team` resource declaratively manages Dash0 teams — the technical name, display
  attributes, and membership — via the `TeamDefinitionV1Alpha1` CRD envelope. Members can be
  referenced by email address or internal Dash0 id; the server resolves emails during
  reconciliation, and the provider rewrites returned ids back to emails on read so state
  matches the user's YAML. Teams are organization-level resources and are not scoped to a
  dataset.
  


### Bug Fixes


- `provider`: Populate `id` and `url` in state after `terraform import` for assets that carry no `dash0.com/origin` label. (#135)
  Assets originally created in the Dash0 UI have no `dash0.com/origin` label, so the previous
  identifier resolver — which matched only on origin — left the imported resource's `id` and `url`
  attributes empty (only a `TF_LOG=INFO` warning surfaced the miss). The resolver now falls back to
  matching the imported identifier against each list item's internal id, so `id` and `url` are
  populated for both CLI/API/Terraform-created assets (where the origin label is present) and
  UI-created assets (where it is absent). Applies to dashboards, views, check rules, synthetic
  checks, recording rules, spam filters, and notification channels.
  

## 1.14.2


### Enhancements


- `provider`: Add AWS CloudFormation integration guide and Terraform example for IaC onboarding. (#76)
  Documents deploying the Dash0 AWS integration via the AWS provider's
  `aws_cloudformation_stack` resource and the hosted v2 CloudFormation template.
  `TechnicalId` is optional for Terraform onboarding — when omitted, the template
  derives the IAM external ID from the CloudFormation stack ID (template 2.2 / CLO-906).
  

## 1.14.1


### Bug Fixes


- `notification_channels`: Resolve perpetual drift on dash0_notification_channel when a check rule or synthetic check binds to the channel by id. (#128)
  The Dash0 API populates `spec.routing.assets` on a notification channel as a
  back-reference whenever a check rule (via the
  `dash0.com/notification-channel-ids` annotation) or a synthetic check (via
  `spec.notifications.channels`) binds to the channel by id. The field is
  discarded on write, so previous releases produced a perpetual diff that
  attempted to wipe the back-reference on every plan. The provider now treats
  `spec.routing.assets` as API-managed and ignores it during comparison.
  
  If a user supplies `spec.routing.assets` on the channel YAML, the provider
  emits a warning on create and update, since the Dash0 API will discard the
  value. Bind a check rule or synthetic check to a channel from the check
  resource instead.
  

## 1.14.0


### Enhancements


- `provider`: Support OAuth-enabled dash0 CLI profiles (#123)
  The provider now accepts profiles authenticated via `dash0 auth login` (OAuth).
  Access tokens are transparently refreshed when close to expiry.
  If the refresh token is expired, a clear error directs the user to re-authenticate.
  

- `provider`: Load Dash0 credentials from a dash0 CLI profile when they are not supplied via attributes or environment variables. (#65)
  Adds an optional `profile` attribute on the provider block and reads from
  the dash0 CLI configuration directory (`~/.dash0` by default, overridable
  via `DASH0_CONFIG_DIR`). Credentials are resolved in this order:
  
    1. `DASH0_API_URL` / `DASH0_AUTH_TOKEN` environment variables (`DASH0_URL`
       remains accepted as a deprecated fallback for the URL).
    2. The `url` / `auth_token` provider attributes.
    3. The CLI profile named by the `profile` attribute; if `profile` is not
       set, the active profile in the dash0 CLI configuration directory.
  

## 1.13.0


### Enhancements


- `provider`: Expose `id` as a computed attribute on every resource (#119)
  All provider resources — dashboards, views, check rules, synthetic checks,
  recording rules, spam filters, and notification channels — now expose a
  computed `id` attribute holding the server-assigned UUID. Reference it (e.g.
  as `${dash0_notification_channel.example.id}`) when wiring one resource's
  identifier into another resource's YAML, where the Dash0 API expects raw
  UUIDs rather than provider-generated origins.
  

## 1.12.0


### Enhancements


- `resources`: Add a computed `url` attribute to the `dash0_dashboard`, `dash0_check_rule`, `dash0_synthetic_check`, `dash0_view` and `dash0_notification_channel` resources that links to the resource in the Dash0 web app (#115)
  The URL is derived from the configured Dash0 API URL and the resource's server-assigned
  identifier. For views, the page is selected based on the view's type. It may be empty for
  self-hosted deployments whose web app uses a custom domain that cannot be derived from the
  API URL.
  

## 1.11.0


### Enhancements


- `provider`: Add `DASH0_MAX_RETRIES` environment variable (#141)
  Configures the maximum number of retries for failed API requests.
  Accepted values: 0–5. Default: 3. Behavior before this change: 1 retry.
  

## 1.10.3


### Enhancements


- `provider`: Document presence on the OpenTofu registry and add Terraform/OpenTofu registry badges to the README. (#101)

- `spam_filters`: Support the `v1alpha2` spam filter shape (`spec.context` scalar) in addition to the existing `v1alpha1` shape (`spec.contexts` list). (#105)
  The provider now dispatches Create/Update against the matching API endpoint based on the
  `apiVersion` declared in `spam_filter_yaml`, and decodes Read responses into either shape.
  

## 1.10.2


### Enhancements


- `dashboards, check_rules, synthetic_checks, views`: `dash0.com/sharing` and `dash0.com/folder-path` metadata annotations are now preserved during drift detection (#98)
  The `dash0.com/sharing` annotation is supported on dashboards, check rules, synthetic checks, and views.
  The `dash0.com/folder-path` annotation is supported on dashboards and views.
  Changes to these annotations now trigger a Terraform plan update. All other metadata annotations remain server-managed and are ignored during drift detection.
  

## 1.10.1


### Bug Fixes


- `spam_filters`: Fix spam filter FilterCriteria format in fixtures, tests, and docs to match the Dash0 AttributeFilter API schema (#96)
  The filter criteria now uses the correct flat format with `operator` and `value` fields
  instead of the incorrect nested `stringValue` format.
  

## 1.10.0


### New Components


- `spam_filters`: Add new `dash0_spam_filter` resource for managing spam filters as code (#93)

## 1.9.1


### Bug Fixes


- `recording_rule_groups`: Fix dataset query parameter not being sent for recording rule create/update API calls (#87)
  Updated dash0-api-client-go to include the fix for passing the dataset query parameter on POST and PUT recording rule endpoints.

## 1.9.0


### New Components


- `recording_rules`: Add `dash0_recording_rule` resource for managing recording rules using the PrometheusRule CRD format (#82)


### Bug Fixes


- `provider`: Detect `metadata.name` changes as drift (#84)
  Previously `YAMLSemanticEqual` treated `metadata.name` as ignorable along with
  server-managed fields (labels, annotations, timestamps). Because resources are
  identified by the `origin` UUID (not the name), a rename in the user's config
  was silently suppressed at plan time — the resource stayed in state under its
  old name while the config asked for a new one. Rename operations via config
  now surface as a plan diff and apply correctly, for every resource type
  (`dash0_check_rule`, `dash0_dashboard`, `dash0_notification_channel`,
  `dash0_synthetic_check`, `dash0_view`).
  

## 1.8.0


### New Components


- `notification_channels`: Add notification channel resource for managing alert delivery integrations (#77)
  New `dash0_notification_channel` resource supporting all channel types (webhook, Slack, email,
  PagerDuty, Opsgenie, Microsoft Teams, Discord, Google Chat, and more). Includes routing rules
  for filtering notifications by labels. Notification channels are organization-level resources
  and are not scoped to a dataset.
  

## 1.7.2


### Enhancements


- `provider`: Rebase provider on dash0-api-client-go and add roundtrip tests (#73)
  Replace the internal check rule converter and model packages with the dash0-api-client-go/yaml
  library, removing duplicated YAML-to-API conversion logic. Add Dockerized roundtrip tests that
  verify each resource type end-to-end against the real Dash0 API.
  


### Bug Fixes


- `views`: Fix flaky view roundtrip test caused by unstable YAML comparison and eventual consistency (#75)
  Replace fmt.Sprint-based sort keys in ResourceYAMLEquivalent with a canonical string function
  that recursively sorts nested structures, ensuring stable order-independent YAML comparison.
  Add retry-based helpers (assert_idempotent, assert_yaml_equivalent_eventually) to tolerate
  eventual consistency of server-managed fields like permissions. Extract the duplicated
  idempotency check pattern into the shared assert_idempotent helper.
  

## v1.7.1 (2026-02-19)

- fix(SUP-678): conditionally ignore spec.permissions and null values in YAML normalization (#53)

## v1.7.0 (2026-02-16)

- build(deps): bump actions/checkout from 6.0.1 to 6.0.2 (#48)
- build(go): skip deprecated GOOS=windows GOARCH=arm build
- build(go): update to 1.26
- feat: add release version to User-Agent request header (#49)
- fix: make YAML semantic comparison resilient to round-trip formatting differences (#51)

## v1.6.3 (2026-01-19)

- build(deps): bump actions/setup-go from 6.1.0 to 6.2.0
- fix: treat zero-value threshold annotations as semantically equivalent

## v1.6.2 (2026-01-19)

- build(deps): bump actions/checkout from 6.0.0 to 6.0.1
- build(deps): bump golang.org/x/sync from 0.18.0 to 0.19.0
- build(deps): bump golangci/golangci-lint-action from 9.1.0 to 9.2.0
- build(deps): bump the terraform group with 2 updates
- build(deps): update Go to 1.25.6 and bump dependencies
- fix: resolve YAML idempotency issue for check_rule and synthetic_check resources
- fix: thresholds of check rules are floating point numbers (#45)
- fix: use RequiresReplace for dataset changes and simplify YAML normalization

## v1.6.1 (2025-11-24)

- build(deps): bump actions/checkout from 5.0.0 to 6.0.0
- build(deps): bump actions/setup-go from 6.0.0 to 6.1.0
- build(deps): bump github.com/hashicorp/terraform-plugin-log
- build(deps): bump golang.org/x/sync from 0.17.0 to 0.18.0
- build(deps): bump golangci/golangci-lint-action from 8.0.0 to 9.0.0
- build(deps): bump golangci/golangci-lint-action from 9.0.0 to 9.1.0
- chore(deps): update to go 1.25.4

## v1.6.0 (2025-10-28)

- feat: add url and auth_token as optional provider configuration attributes
- feat: make sure that environment variables take precedence over configuration

## v1.5.3 (2025-10-20)

- SUP-214: incomplete terraform documentation missing what customers (#30)
- build(deps): bump github.com/hashicorp/terraform-plugin-docs
- fix: update synthetic check locations

## v1.5.2 (2025-10-14)

- build(deps): bump github.com/hashicorp/terraform-plugin-framework
- build(deps): bump the terraform group with 3 updates
- build: update to go 1.25
- fix: handle `dash0-enabled` annotation correctly
- refactor: adjust naming to be closer to golang best practices
- refactor: move client code into subpackage
- refactor: move resource models into subpackage
- refactor: remove redundant query code from client package
- refactor: seperate converter/normalizer code into a subpackage

## v1.5.1 (2025-09-08)

- fix: change repo link

## v1.5.0 (2025-09-08)

## v1.4.0 (2025-09-08)

- build(deps): bump actions/checkout from 4.2.2 to 5.0.0
- build(deps): bump actions/setup-go from 5.4.0 to 5.5.0
- build(deps): bump actions/setup-go from 5.5.0 to 6.0.0
- build(deps): bump github.com/stretchr/testify from 1.8.3 to 1.11.1
- build(deps): bump golang.org/x/sync from 0.12.0 to 0.16.0
- build(deps): bump golang.org/x/sync from 0.16.0 to 0.17.0
- build(deps): bump goreleaser/goreleaser-action from 6.3.0 to 6.4.0
- build(deps): bump the terraform group across 1 directory with 4 updates
- feat: add support for check rules
- feat: support views (#18)
- fix: make normalizer ignore different ordering in slices/arrays (#19)

## v1.3.0 (2025-08-22)

- feat: support synthetic checks (#12)

## v1.2.1 (2025-05-02)

- fix: update generated docs

## v1.2.0 (2025-05-02)

## v1.1.0 (2025-05-02)

## v1.0.0 (2025-05-01)

- perf: Limit HTTP client to 10 concurrent requests

## v0.1.1 (2025-05-01)

- build(deps): bump crazy-max/ghaction-import-gpg from 6.2.0 to 6.3.0
- improve: Add small delay before calling API to avoid rate limiting (#4)

## v0.1.0 (2025-04-30)

- build(deps): bump actions/setup-go from 5.2.0 to 5.4.0 (#2)
- build(deps): bump goreleaser/goreleaser-action from 6.2.1 to 6.3.0 (#1)
- feat: support dashboard state import

## v0.0.5 (2025-04-30)

## v0.0.4 (2025-04-30)

## v0.0.3 (2025-04-30)

## v0.0.2 (2025-04-30)

- fix: CRUD for dashboards

## v0.0.1 (2025-04-30)

- feat: initial setup
