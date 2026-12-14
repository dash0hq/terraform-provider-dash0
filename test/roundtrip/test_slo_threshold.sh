#!/usr/bin/env bash
# Roundtrip test for a dash0_slo with a thresholdMetric indicator and
# Timeslices budgeting.

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
source "${SCRIPT_DIR}/common.sh"

WORK_DIR="$(mktemp -d)"
trap 'rm -rf "$WORK_DIR"' EXIT

info "=== Roundtrip test: dash0_slo (threshold + Timeslices) ==="
info "Working directory: ${WORK_DIR}"
info "Dataset: ${DATASET}"

# ---------------------------------------------------------------------------
# Step 0: Provider config
# ---------------------------------------------------------------------------
write_provider_tf "$WORK_DIR"

write_threshold_slo_yaml() {
  local op="$1" value="$2" time_slices="${3:-}"
  cat > "${WORK_DIR}/slo.yaml" <<YAMLEOF
apiVersion: openslo.com/v1
kind: SLO
metadata:
  name: roundtrip-test-threshold-slo
  annotations:
    dash0.com/display-name: Roundtrip test threshold SLO
    dash0.com/enabled: "true"
spec:
  description: The p99 latency of checkout requests stays at or under 500 ms in 99 percent of minutes.
  service: checkout
  budgetingMethod: Timeslices
  timeWindow:
    - duration: 28d
      isRolling: true
  indicator:
    metadata:
      name: checkout-p99-latency
    spec:
      thresholdMetric:
        metricSource:
          type: Prometheus
          spec:
            query: 'histogram_quantile(0.99, sum(rate({otel_metric_name="http.server.request.duration", service_name="checkout"}[1m]))) * 1000'
  objectives:
    - displayName: "checkout: p99 at most 500 ms"
      target: 0.99
      op: ${op}
      value: ${value}
YAMLEOF
  if [[ "$time_slices" == "with-time-slices" ]]; then
    cat >> "${WORK_DIR}/slo.yaml" <<'YAMLEOF'
      timeSliceWindow: 1m
      timeSliceTarget: 1
YAMLEOF
  fi
}

# ---------------------------------------------------------------------------
# Step 1: Create SLO
# ---------------------------------------------------------------------------
info "Step 1: Creating threshold SLO via Terraform..."

write_threshold_slo_yaml lte 500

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
info "Step 2: Verifying SLO exists via dash0 CLI..."

CLI_OUTPUT="$(dash0 slos get "$ORIGIN" --dataset "$DATASET" -o yaml 2>&1)" \
  || fail "dash0 CLI could not find SLO ${ORIGIN}"
echo "$CLI_OUTPUT"

info "Step 2b: Checking YAML equivalence (uploaded vs downloaded)..."
assert_yaml_equivalent "${WORK_DIR}/slo.yaml" "$CLI_OUTPUT" \
  || fail "Uploaded and downloaded SLO YAMLs are not equivalent"
info "SLO equivalence check PASSED."

# ---------------------------------------------------------------------------
# Step 3: Idempotency after create
# ---------------------------------------------------------------------------
info "Step 3: Planning without changes (idempotency after create)..."
assert_idempotent "$WORK_DIR"

# ---------------------------------------------------------------------------
# Step 4: Update op and value, add timeSliceWindow and timeSliceTarget
# ---------------------------------------------------------------------------
info "Step 4: Updating SLO (changing op and value, adding timeSliceWindow and timeSliceTarget)..."

write_threshold_slo_yaml lt 400 with-time-slices
assert_plan_has_changes "$WORK_DIR" "the op, value and time slice change"

TF_VAR_dataset="$DATASET" tf_apply "$WORK_DIR"
info "SLO updated."

CLI_OUTPUT="$(dash0 slos get "$ORIGIN" --dataset "$DATASET" -o yaml 2>&1)"
assert_yaml_equivalent "${WORK_DIR}/slo.yaml" "$CLI_OUTPUT" \
  || fail "CLI output does not reflect the op, value and time slice update"
info "Update verified via CLI."

info "Step 4b: Planning without changes (idempotency after update)..."
assert_idempotent "$WORK_DIR"

# ---------------------------------------------------------------------------
# Step 5: Import
# ---------------------------------------------------------------------------
info "Step 5: Removing SLO from state and importing it again..."

tf_state_rm "$WORK_DIR" dash0_slo.test
TF_VAR_dataset="$DATASET" tf_import "$WORK_DIR" dash0_slo.test "${DATASET},${ORIGIN}" \
  || fail "terraform import failed for ${DATASET},${ORIGIN}"

info "Step 5b: Planning without changes (idempotency after import)..."
assert_idempotent "$WORK_DIR"

# ---------------------------------------------------------------------------
# Step 6: Destroy
# ---------------------------------------------------------------------------
info "Step 6: Destroying SLO via Terraform..."
TF_VAR_dataset="$DATASET" tf_destroy "$WORK_DIR"
info "SLO destroyed."

# ---------------------------------------------------------------------------
# Step 7: Verify deletion
# ---------------------------------------------------------------------------
info "Step 7: Verifying SLO is gone..."
assert_deleted_via_tf "$WORK_DIR"

info "=== dash0_slo threshold roundtrip test PASSED ==="
