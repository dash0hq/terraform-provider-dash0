#!/usr/bin/env bash
# Roundtrip test for the dash0.com/enable-default-check-rules annotation of a
# dash0_slo, which turns the SLO's built-in burn-rate check rule on or off.

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
source "${SCRIPT_DIR}/common.sh"

WORK_DIR="$(mktemp -d)"
trap 'rm -rf "$WORK_DIR"' EXIT

info "=== Roundtrip test: dash0_slo (built-in alert annotation) ==="
info "Working directory: ${WORK_DIR}"
info "Dataset: ${DATASET}"

# ---------------------------------------------------------------------------
# Step 0: Provider config
# ---------------------------------------------------------------------------
write_provider_tf "$WORK_DIR"

# Usage: write_slo_yaml [<dash0.com/enable-default-check-rules value>]
write_slo_yaml() {
  local enable_default_check_rules="${1:-}"
  {
    cat <<'YAMLEOF'
apiVersion: openslo.com/v1
kind: SLO
metadata:
  name: roundtrip-test-built-in-alert-slo
  annotations:
    dash0.com/display-name: Roundtrip test built-in alert SLO
YAMLEOF
    if [[ -n "$enable_default_check_rules" ]]; then
      printf '    dash0.com/enable-default-check-rules: "%s"\n' "$enable_default_check_rules"
    fi
    cat <<'YAMLEOF'
spec:
  description: 99 percent of checkout HTTP requests succeed over a rolling 28-day window.
  service: checkout
  budgetingMethod: Occurrences
  timeWindow:
    - duration: 28d
      isRolling: true
  indicator:
    metadata:
      name: checkout-success-ratio
    spec:
      ratioMetric:
        counter: true
        good:
          metricSource:
            type: Prometheus
            spec:
              query: 'http_server_request_duration_seconds_count{service_name="checkout",http_response_status_code!~"5.."}'
        total:
          metricSource:
            type: Prometheus
            spec:
              query: 'http_server_request_duration_seconds_count{service_name="checkout"}'
  objectives:
    - displayName: 99% availability
      target: 0.99
YAMLEOF
  } > "${WORK_DIR}/slo.yaml"
}

# Usage: assert_slo_matches_config_via_cli <dash0.com/built-in-alert-enabled value>
assert_slo_matches_config_via_cli() {
  local built_in_alert_enabled="$1"
  local cli_output
  cli_output="$(dash0 slos get "$ORIGIN" --dataset "$DATASET" -o yaml 2>&1)" \
    || fail "dash0 CLI could not find SLO ${ORIGIN}"
  echo "$cli_output"

  assert_yaml_equivalent "${WORK_DIR}/slo.yaml" "$cli_output" \
    || fail "Uploaded and downloaded SLO YAMLs are not equivalent"
  echo "$cli_output" | grep -Eq "dash0.com/built-in-alert-enabled: [\"']?${built_in_alert_enabled}[\"']?$" \
    || fail "Expected dash0.com/built-in-alert-enabled: ${built_in_alert_enabled} via CLI"
}

# ---------------------------------------------------------------------------
# Step 1: Create SLO with the built-in alert turned off
# ---------------------------------------------------------------------------
info "Step 1: Creating SLO with dash0.com/enable-default-check-rules: \"false\"..."

write_slo_yaml false

cat > "${WORK_DIR}/main.tf" <<'EOF'
resource "dash0_slo" "test" {
  dataset  = var.dataset
  slo_yaml = file("${path.module}/slo.yaml")
}

variable "dataset" {
  type = string
}

output "origin" {
  value = dash0_slo.test.origin
}
EOF

tf_init "$WORK_DIR"
TF_VAR_dataset="$DATASET" tf_apply "$WORK_DIR"

ORIGIN="$(TF_VAR_dataset="$DATASET" tf_output "$WORK_DIR" origin)"
info "Created SLO with origin: ${ORIGIN}"

# ---------------------------------------------------------------------------
# Step 2: Verify via dash0 CLI
# ---------------------------------------------------------------------------
info "Step 2: Verifying the annotation and the built-in alert state via dash0 CLI..."
assert_slo_matches_config_via_cli false
info "Built-in alert is off."

info "Step 2b: Planning without changes (idempotency after create)..."
assert_idempotent "$WORK_DIR"

# ---------------------------------------------------------------------------
# Step 3: Turn the built-in alert on
# ---------------------------------------------------------------------------
info "Step 3: Changing dash0.com/enable-default-check-rules to \"true\"..."

write_slo_yaml true
assert_plan_has_changes "$WORK_DIR" "the dash0.com/enable-default-check-rules change"

TF_VAR_dataset="$DATASET" tf_apply "$WORK_DIR"
assert_slo_matches_config_via_cli true
info "Built-in alert is on."

info "Step 3b: Planning without changes (idempotency after update)..."
assert_idempotent "$WORK_DIR"

# ---------------------------------------------------------------------------
# Step 4: Remove the annotation
# ---------------------------------------------------------------------------
info "Step 4: Removing dash0.com/enable-default-check-rules..."

write_slo_yaml
assert_plan_has_changes "$WORK_DIR" "the removal of dash0.com/enable-default-check-rules"

TF_VAR_dataset="$DATASET" tf_apply "$WORK_DIR"
assert_slo_matches_config_via_cli true
info "Built-in alert stays on without the annotation."

info "Step 4b: Planning without changes (idempotency without the annotation)..."
assert_idempotent "$WORK_DIR"

# ---------------------------------------------------------------------------
# Step 5: Destroy
# ---------------------------------------------------------------------------
info "Step 5: Destroying SLO via Terraform..."
TF_VAR_dataset="$DATASET" tf_destroy "$WORK_DIR"
info "SLO destroyed."

# ---------------------------------------------------------------------------
# Step 6: Verify deletion
# ---------------------------------------------------------------------------
info "Step 6: Verifying SLO is gone..."
assert_deleted_via_tf "$WORK_DIR"

info "=== dash0_slo built-in alert roundtrip test PASSED ==="
