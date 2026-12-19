---
page_title: "Guide: Import existing Dash0 assets into Terraform"
subcategory: ""
description: |-
  Adopt dashboards, check rules, views, synthetic checks, recording rules, notification channels, spam filters, teams, datasets, auth tokens, SLOs, time series aggregations, sampling rules, signal-to-metrics rules, telemetry transformation rules, generative AI evaluations, and Agent0 custom skills that already exist in Dash0 into Terraform state, without recreating them.
---

# Import existing Dash0 assets into Terraform

Most teams try Dash0 through the UI or the [Dash0 CLI](https://dash0.com/docs/dash0/miscellaneous/tooling/dash0-cli/about) before adopting the Terraform Provider.
This guide covers moving those existing assets into Terraform state, so that the provider becomes the source of truth without recreating anything server-side.

## What "import" does here

Every Dash0 asset has a stable identifier the API uses for GET/PUT/DELETE.
The Dash0 CLI surfaces it as the `ORIGIN` column of `dash0 <asset> list -o wide` when set, or falls back to the `ID` column otherwise — both are accepted by the API's read/write endpoints.
Under the JSON list output, the exact field varies by asset kind:

| Asset kind | JSON path that carries the identifier |
|-----------|---------------------------------------|
| Check rules | `.id` (top-level; check rules have no `metadata` field in the list response) |
| Dashboards | `.metadata.dash0Extensions.id` |
| Datasets | `.metadata.labels["dash0.com/id"]` (the dataset slug; always set) |
| Notification channels | `.metadata.labels["dash0.com/id"]` |
| Recording rules | `.metadata.labels["dash0.com/id"]` |
| Generative AI evaluations, sampling rules, signal-to-metrics rules, SLOs, spam filters, synthetic checks, views | `.metadata.labels["dash0.com/origin"]` (API-created) or `.metadata.labels["dash0.com/id"]` (UI-created; the origin label is absent) |
| Teams | `.id` (top-level; teams have no `metadata` wrapper in the list response) |
| Telemetry transformation rules | `.metadata.labels["dash0.com/origin"]` when set, or `.metadata.labels["dash0.com/id"]`; either works as the import ID |
| Time series aggregations | `.metadata.labels["dash0.com/origin"]` (always set; the origin label is mandatory on every aggregation) |
| Auth tokens | `.metadata.labels["dash0.com/id"]` (a UUID), or `.metadata.labels["dash0.com/origin"]` when set; either works as the import ID |
| Agent0 custom skills | `.metadata.labels["dash0.com/origin"]` when set, or `.metadata.labels["dash0.com/id"]` (UI-created skills have no origin); either works as the import ID |

For assets created by the Terraform Provider the identifier is a `tf_`-prefixed value; for assets created via the Dash0 UI or CLI it is a UUID (sometimes prefixed `api-`).

When Terraform imports an existing asset, it reads that identifier from Dash0 and keeps it verbatim in state; subsequent updates target the same identifier via `PUT`, so the asset is never recreated or renamed.

That preservation has one visible consequence: assets you imported keep whatever identifier Dash0 originally assigned them, while assets *newly created* by the Terraform Provider get `tf_`-prefixed origins.
After adopting a mix of both, the identifier prefix is no longer a reliable "managed by Terraform" indicator — the Terraform state file is.

## Prerequisites

- The Terraform Provider set up as in the [Quickstart](../quickstart) — credentials exported, `provider "dash0" {}` block declared.
  If you authenticate against Dash0 with an OAuth profile (`dash0 auth login`, token prefix `dash0_at_`) rather than a secret `dash0_sk_` or `auth_` token, the Quickstart's env-var recipe will not work — use the [profile-based provider block](../configuration#option-3-dash0-cli-profile) instead so the provider can transparently refresh the access token.
- Terraform >= 1.5 (or OpenTofu >= 1.6) if you want to use declarative `import` blocks with config generation (recommended for more than a handful of assets).
- The [Dash0 CLI](https://dash0.com/docs/dash0/miscellaneous/tooling/dash0-cli/about) authenticated against the same organization and dataset — the walkthroughs below use it to discover origins and export YAML in one step.
  The Dash0 UI works too; the CLI is just scriptable.

## Step 1: Find the identifiers to import

The Dash0 CLI's wide-format list surfaces `NAME`, `ID`, `DATASET`, and `ORIGIN` for every asset in one table — good for eyeballing which assets to adopt:

```sh
dash0 dashboards list --dataset "$DATASET" -o wide --limit 500
```

The default `--limit` is 50, so bump it (or paginate) for any organization with more assets than that.
Use the value in the `ORIGIN` column when it is populated; when it is empty (typical for assets originally created in the Dash0 UI), use the `ID` column instead — the API accepts either.

The same pattern works for every dataset-scoped asset kind — `dash0 views list`, `dash0 check-rules list`, `dash0 synthetic-checks list`, `dash0 recording-rules list`, `dash0 slos list`, `dash0 -X spam-filters list`, `dash0 -X evals list` (experimental commands need `-X` or `--experimental`), and `dash0 tsa list` (the alias for `dash0 time-series-aggregations list`; with an auth token, the time series aggregation commands need the `*:read` action to read and the `*` action to write).
The CLI has no sampling-rules command yet; list sampling rules with the raw API command `dash0 -X api /api/sampling-rules --dataset "$DATASET"`, which prints them under `.samplingRules`.
The CLI has no signal-to-metrics command yet; list signal-to-metrics rules with the raw API command `dash0 -X api /api/signal-to-metrics --dataset "$DATASET"`, which prints them under `.signalToMetrics`.
Telemetry transformation rules also use the raw API command, not a dedicated CLI subcommand:

```sh
dash0 -X api /api/telemetry-transformation-rules --dataset "$DATASET" \
  | jq -r '.telemetryTransformationRules[] | [.spec.display.name, (.metadata.labels["dash0.com/origin"] // .metadata.labels["dash0.com/id"])] | @tsv'
```

The list response omits `spec.examples`.
Use it only to discover identifiers, then export each rule with a full GET as described below.
Notification channels are organization-scoped, do not accept `--limit`, and do not offer `-o wide`; use `-o json` or `-o table` instead.
Agent0 custom skills are organization-scoped too; list them with `dash0 -X agent0 skills list -o json`.

For scripting, the identifier field varies by asset kind (see the table in the previous section).
The examples below use dashboards and notification channels:

```sh
# Dashboards: identifier at .metadata.dash0Extensions.id
dash0 dashboards list --dataset "$DATASET" -o json --limit 500 \
  | jq -r '.[] | [.spec.display.name, .metadata.dash0Extensions.id] | @tsv'
```

```sh
# Notification channels: identifier at .metadata.labels["dash0.com/id"]
dash0 -X notification-channels list -o json \
  | jq -r '.[] | [.metadata.name, .metadata.labels["dash0.com/id"]] | @tsv'
```

For views, synthetic checks, spam filters, SLOs, sampling rules, signal-to-metrics rules, and generative AI evaluations, replace the jq path with `.metadata.labels["dash0.com/origin"] // .metadata.labels["dash0.com/id"]` — the origin label is present on CLI/API/Terraform-created assets and absent on UI-created ones, and the `//` operator falls through to the id label when the origin one is null.
For check rules, the identifier lives at the top-level `.id` (check rules have no `metadata` wrapper in the list response).

See the [Asset CRUD commands reference](https://dash0.com/docs/dash0/miscellaneous/tooling/dash0-cli/commands#asset-crud-commands) for the full set of `list`/`get` flags and output formats.

Pick the identifiers you want to adopt into Terraform.
To script the flow end-to-end, capture one into a shell variable by filtering on the display name (adjust the jq path to match your target asset kind):

```sh
IDENTIFIER=$(dash0 dashboards list --dataset "$DATASET" -o json --limit 500 \
  | jq -r '.[] | select(.spec.display.name == "Checkout Overview") | .metadata.dash0Extensions.id')
```

The examples below reference `$IDENTIFIER` for that reason; substitute the literal value if you're running the commands by hand.

## Step 2 (single asset): imperative `terraform import`

For one or a handful of assets, the imperative flow is:

1. Export the current YAML from Dash0, so `terraform plan` after the import sees no diff:

   ```sh
   dash0 dashboards get "$IDENTIFIER" --dataset "$DATASET" -o yaml > checkout-overview.yaml
   ```

2. Declare a matching resource in Terraform, pointing at the exported file:

   ```terraform
   resource "dash0_dashboard" "checkout_overview" {
     dataset        = "default"
     dashboard_yaml = file("${path.module}/checkout-overview.yaml")
   }
   ```

   `${path.module}` resolves to the directory containing the `.tf` file, so run the `dash0 … get` command in step 2.1 from the same directory (or export to an absolute path and update the `file()` argument accordingly).

3. Import the resource into Terraform state.
   The import ID format is `dataset,identifier` — comma-separated, no whitespace:

   ```sh
   terraform import dash0_dashboard.checkout_overview "$DATASET,$IDENTIFIER"
   ```

4. Confirm parity.
   For an interactive check, run `terraform plan` and expect the "No changes" summary line.
   In a script or CI, use `-detailed-exitcode` — Terraform returns `0` when there is nothing to change, `2` when a diff is planned, and `1` on error:

   ```sh
   terraform plan -detailed-exitcode
   ```

   If the plan shows a diff, the exported YAML and the imported state disagree on some field the server rewrote — the provider normalizes both sides before comparison (stripping `metadata.labels`, `metadata.dash0Extensions`, and other server-managed metadata), so those never show up as drift.
   Any remaining diff is a real change worth resolving before you commit the file.

~> **Note:** For views specifically, assets originally created in the Dash0 UI carry `dash0.com/source: userdefined` and are read-only server-side. Import succeeds, `plan` reports no changes, but a subsequent `terraform apply` that modifies the YAML fails with `400 Bad Request: This operation does not support user-defined or built-in views.` Check with `dash0 views get "$IDENTIFIER" --dataset "$DATASET" -o yaml | grep dash0.com/source` before treating an imported view as fully manageable — if the source is `userdefined` or `builtin`, the view will need to be re-created via Terraform (destroy + apply) rather than updated in place, and only then will subsequent `terraform apply` calls work as expected.

Repeat for each asset.

### Import a telemetry transformation rule

For [`dash0_telemetry_transformation_rule`](../resources/telemetry-transformation-rule), set `$IDENTIFIER` to the rule's origin or server-assigned ID from the list response.
Export the full rule, including its stored examples, through the raw API command.
Remove the exported `dash0.com/updated-at` annotation before using the file as managed configuration:

```sh
dash0 -X api "/api/telemetry-transformation-rules/$IDENTIFIER" --dataset "$DATASET" \
  | jq 'del(.metadata.annotations["dash0.com/updated-at"])' > telemetry-transformation-rule.yaml
```

The command writes JSON, which is also valid YAML.
Keep the `examples[].otlp` values as JSON objects, not JSON-encoded strings.
The removed annotation is a concurrency token; retaining a copied timestamp can make a later update fail with `superseded_version`.

Declare the resource using the same dataset as the existing rule:

```terraform
resource "dash0_telemetry_transformation_rule" "normalize_user_id" {
  dataset                            = "default"
  telemetry_transformation_rule_yaml = file("${path.module}/telemetry-transformation-rule.yaml")
}
```

Import by origin or ID using the `dataset,identifier` format:

```sh
terraform import dash0_telemetry_transformation_rule.normalize_user_id "$DATASET,$IDENTIFIER"
```

Check that the imported configuration has no changes before editing it:

```sh
terraform plan -detailed-exitcode
```

Keep `kind: Dash0TelemetryTransformationRule` and an explicit `spec.enabled` in the document.
For a log rule, use `spec.signal: logs` and `spec.context: log`.
Each entry of `spec.transformations` needs a `name` and an ordered `statements` list.
Transformations and their statements run in the order written, so do not sort these arrays.
`spec.conditions` is optional; `spec.priority` defaults to `200` when omitted.

~> **Note:** A PUT replaces the whole spec. Keep `spec.examples` in the managed file to preserve them, change them deliberately to update them, or omit them deliberately to delete them. Never use a list entry as the managed document, because the list omits examples.

Examples are stored configuration, not ingested telemetry, and telemetry retention does not remove them.
Use synthetic data in examples, and keep test rules disabled with `spec.enabled: false` so they do not change ingestion.
Terraform creates new rules with POST and a fresh `tf_`-prefixed origin in `metadata.labels`.
Updates use PUT on an existing origin or ID, never an upsert.
Changing `dataset` replaces the rule with a fresh origin rather than moving the imported rule.

## Step 2 (many assets): declarative `import` blocks

For dozens of assets, Terraform 1.5+'s declarative `import` block plus config generation removes the resource-shell boilerplate.

Write an `import.tf` file with one `import` block per asset:

```terraform
import {
  to = dash0_dashboard.checkout_overview
  id = "default,<identifier>"
}

import {
  to = dash0_dashboard.payments_overview
  id = "default,<other-identifier>"
}
```

Generate the corresponding resource blocks in one pass:

```sh
terraform plan -generate-config-out=generated.tf
```

Terraform writes matching `resource "dash0_dashboard" "…"` blocks into `generated.tf`, populated from what it read from Dash0.
The `dashboard_yaml` attribute lands as an inline `jsonencode({...})` block rather than the `file()` sidecar pattern shown in the imperative flow — refactor it to `file(...)` after the import if you prefer YAML sidecars.

The import blocks themselves are only *processed* by `terraform apply`, so:

1. Keep `import.tf` in place.
2. Run `terraform apply` — this performs the imports, populates state, and reports something like *Import complete! Resources: N imported.*
3. **Only after `terraform apply` succeeds**, delete `import.tf`.
   The imports have been recorded in state at that point.

~> **Note:** Deleting `import.tf` before `terraform apply` runs is the most common trap here. With no import blocks and no state, Terraform sees the resource blocks in `generated.tf` as brand-new resources and creates duplicate assets on the server with fresh `tf_`-prefixed origins. Delete `import.tf` only after `apply` reports the imports as complete.

You can script the `import` blocks themselves from the identifier listing in step 1.
Terraform identifiers must start with a letter, so the snippet below sanitizes `spec.display.name` (or falls back to `metadata.dash0Extensions.id`) and prefixes it with `d_`:

```sh
dash0 dashboards list --dataset "$DATASET" -o json --limit 500 \
  | jq -r --arg ds "$DATASET" '.[] | "import {\n  to = dash0_dashboard.d_\((.spec.display.name // .metadata.dash0Extensions.id) | ascii_downcase | gsub("[^a-z0-9]+"; "_") | sub("_+$"; ""))\n  id = \"\($ds),\(.metadata.dash0Extensions.id)\"\n}\n"' \
  > import.tf
```

The recipe above is dashboard-specific.
Adjust the jq path (`.metadata.dash0Extensions.id`) to match your target asset kind per the identifier table in [What "import" does here](#what-import-does-here).

Sanity-check the resource addresses in `import.tf` — the sanitizer may still collide if two assets share the same display name — and fix any duplicates by hand before running `terraform plan`.

## Organization-scoped assets: identifier only, no dataset

`dash0_notification_channel`, `dash0_team`, `dash0_dataset`, `dash0_auth_token`, and `dash0_custom_skill` are organization-scoped, not dataset-scoped, so their import IDs drop the dataset prefix:

```sh
terraform import dash0_notification_channel.slack_alerts "<identifier>"
terraform import dash0_team.backend "<identifier>"
terraform import dash0_dataset.staging "<slug>"
terraform import dash0_auth_token.ingest "<id-or-origin>"
terraform import dash0_custom_skill.incident_response "<id-or-origin>"
```

Every other asset kind — dashboards, check rules, views, synthetic checks, recording rules, spam filters, SLOs, time series aggregations, sampling rules, signal-to-metrics rules, telemetry transformation rules, and generative AI evaluations — uses the `dataset,identifier` shape.

## Verifying imported resources

After importing, `terraform plan` is the authoritative parity check.
Beyond that, three things are worth spot-checking:

- **Identifier preservation.** `terraform state show dash0_dashboard.checkout_overview` should print the identifier you imported (`origin = "..."`), not a fresh `tf_`-prefixed value.
- **`id` and `url` attributes.** Both are computed after import — `id` is Dash0's server-assigned UUID, `url` deep-links into the Dash0 web app.
  Neither round-trips into Dash0; they exist so other resources can reference the imported asset.
  Telemetry transformation rules expose computed `origin` and `id` attributes, but no `url` attribute.
- **Cross-resource references.** A `dash0_check_rule` that names a `dash0_notification_channel` by its `id` in the `dash0.com/notification-channel-ids` annotation still resolves after an import — the channel's `id` attribute is populated during import, just as it is after a Terraform-driven create.
- **API-managed `spec.routing.assets` on imported channels.** An imported `dash0_notification_channel` that check rules or synthetic checks bind to shows a populated `spec.routing.assets` — do not copy it into your configuration.
  It is a server-derived back-reference: the API discards any value supplied on write (the provider warns if you set it), and the provider excludes it from drift comparison.
  Bind a check rule via its `dash0.com/notification-channel-ids` annotation, or a synthetic check via its `spec.notifications.channels`.

- **Per-user and imported fields on custom skills.** Remove `metadata.annotations` and `spec.source` from an exported `dash0_custom_skill` before using it as configuration: the provider rejects the per-user `dash0.com/enabled` annotation and `spec.source`.
  A custom skill created in the Dash0 UI has no origin, so its `origin` attribute stays null and the provider addresses it by `id`.

~> **Note:** A stubborn `plan` diff on a `dash0_spam_filter` import that survives re-exporting the YAML is almost always an `apiVersion` mismatch — the provider dispatches on it, so `apiVersion: v1alpha1` (the older `spec.contexts` list shape) and `apiVersion: v1alpha2` (the newer `spec.context` single-value shape) are treated as distinct schemas.

## What's next

- **[Configuration](../configuration)** — the full `provider` block schema and authentication reference.
- **Resource reference** — the sibling pages under Resources document per-resource schemas and `terraform import` syntax.
- **[About Managing as Code](https://dash0.com/docs/dash0/miscellaneous/manage-as-code/about-managing-as-code)** — the higher-level page on managing Dash0 assets across the Terraform Provider, the Dash0 Operator for Kubernetes, and the Dash0 CLI.
