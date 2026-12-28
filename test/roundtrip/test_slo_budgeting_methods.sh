#!/usr/bin/env bash

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
source "${SCRIPT_DIR}/common.sh"

WORK_DIR="$(mktemp -d)"
trap 'rm -rf "$WORK_DIR"' EXIT

info "=== Roundtrip test: dash0_slo (ratio + Timeslices, threshold + Occurrences) ==="
info "Working directory: ${WORK_DIR}"
info "Dataset: ${DATASET}"

write_provider_tf "$WORK_DIR"

write_ratio_timeslices_yaml() {
  local time_slice_target="$1"
  cat > "${WORK_DIR}/ratio_timeslices.yaml" <<YAMLEOF
apiVersion: openslo.com/v1
kind: SLO
metadata:
  name: roundtrip-test-ratio-timeslices-slo
  annotations:
    dash0.com/display-name: Roundtrip test ratio SLO with time slices
    dash0.com/enabled: "true"
spec:
  description: Enough checkout requests succeed in 99 percent of minutes.
  service: checkout
  budgetingMethod: Timeslices
  timeWindow:
    - duration: 28d
      isRolling: true
  indicator:
    metadata:
      name: checkout-success-ratio-by-minute
    spec:
      ratioMetric:
        counter: true
        good:
          metricSource:
            type: Prometheus
            spec:
              query: '{otel_metric_name="dash0.spans", service_name="checkout", otel_span_kind="SERVER", otel_span_status_code!="ERROR"}'
        total:
          metricSource:
            type: Prometheus
            spec:
              query: '{otel_metric_name="dash0.spans", service_name="checkout", otel_span_kind="SERVER"}'
  objectives:
    - displayName: Success in 99% of minutes
      target: 0.99
      timeSliceTarget: ${time_slice_target}
YAMLEOF
}

write_threshold_occurrences_yaml() {
  local value="$1"
  cat > "${WORK_DIR}/threshold_occurrences.yaml" <<YAMLEOF
apiVersion: openslo.com/v1
kind: SLO
metadata:
  name: roundtrip-test-threshold-occurrences-slo
  annotations:
    dash0.com/display-name: Roundtrip test threshold SLO with occurrences
    dash0.com/enabled: "true"
spec:
  description: The p99 latency of checkout requests stays within the limit in 99 percent of minutes.
  service: checkout
  budgetingMethod: Occurrences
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
    - displayName: p99 within the limit in 99% of minutes
      target: 0.99
      op: lte
      value: ${value}
YAMLEOF
}

assert_slo_matches_file() {
  local origin="$1" file="$2" cli_output
  cli_output="$(dash0 slos get "$origin" --dataset "$DATASET" -o yaml 2>&1)" \
    || fail "dash0 CLI could not find SLO ${origin}"
  echo "$cli_output"
  assert_yaml_equivalent "$file" "$cli_output" \
    || fail "${file} and the downloaded SLO ${origin} are not equivalent"
}

info "Step 1: Creating both SLOs via Terraform..."

write_ratio_timeslices_yaml 0.95
write_threshold_occurrences_yaml 500

cat > "${WORK_DIR}/main.tf" <<'EOF'
resource "dash0_slo" "ratio_timeslices" {
  dataset  = var.dataset
  slo_yaml = file("${path.module}/ratio_timeslices.yaml")
}

resource "dash0_slo" "threshold_occurrences" {
  dataset  = var.dataset
  slo_yaml = file("${path.module}/threshold_occurrences.yaml")
}

variable "dataset" {
  type = string
}

output "ratio_timeslices_origin" {
  value = dash0_slo.ratio_timeslices.origin
}

output "threshold_occurrences_origin" {
  value = dash0_slo.threshold_occurrences.origin
}
EOF

tf_init "$WORK_DIR"
TF_VAR_dataset="$DATASET" tf_apply "$WORK_DIR"

RATIO_ORIGIN="$(TF_VAR_dataset="$DATASET" tf_output "$WORK_DIR" ratio_timeslices_origin)"
THRESHOLD_ORIGIN="$(TF_VAR_dataset="$DATASET" tf_output "$WORK_DIR" threshold_occurrences_origin)"
info "Created SLOs with origins: ${RATIO_ORIGIN}, ${THRESHOLD_ORIGIN}"

info "Step 2: Checking YAML equivalence (uploaded vs downloaded)..."
assert_slo_matches_file "$RATIO_ORIGIN" "${WORK_DIR}/ratio_timeslices.yaml"
assert_slo_matches_file "$THRESHOLD_ORIGIN" "${WORK_DIR}/threshold_occurrences.yaml"
info "SLO equivalence check PASSED."

info "Step 3: Planning without changes (idempotency after create)..."
assert_idempotent "$WORK_DIR"

info "Step 4: Updating both SLOs (changing timeSliceTarget and value)..."

write_ratio_timeslices_yaml 0.9
assert_plan_has_changes "$WORK_DIR" "the timeSliceTarget change"
TF_VAR_dataset="$DATASET" tf_apply "$WORK_DIR"

write_threshold_occurrences_yaml 400
assert_plan_has_changes "$WORK_DIR" "the value change"
TF_VAR_dataset="$DATASET" tf_apply "$WORK_DIR"

assert_slo_matches_file "$RATIO_ORIGIN" "${WORK_DIR}/ratio_timeslices.yaml"
assert_slo_matches_file "$THRESHOLD_ORIGIN" "${WORK_DIR}/threshold_occurrences.yaml"
info "Updates verified via CLI."

info "Step 4b: Planning without changes (idempotency after update)..."
assert_idempotent "$WORK_DIR"

info "Step 5: Removing both SLOs from state and importing them again..."

tf_state_rm "$WORK_DIR" dash0_slo.ratio_timeslices
TF_VAR_dataset="$DATASET" tf_import "$WORK_DIR" dash0_slo.ratio_timeslices "${DATASET},${RATIO_ORIGIN}" \
  || fail "terraform import failed for ${DATASET},${RATIO_ORIGIN}"

tf_state_rm "$WORK_DIR" dash0_slo.threshold_occurrences
TF_VAR_dataset="$DATASET" tf_import "$WORK_DIR" dash0_slo.threshold_occurrences "${DATASET},${THRESHOLD_ORIGIN}" \
  || fail "terraform import failed for ${DATASET},${THRESHOLD_ORIGIN}"

info "Step 5b: Planning without changes (idempotency after import)..."
assert_idempotent "$WORK_DIR"

info "Step 6: Destroying both SLOs via Terraform..."
TF_VAR_dataset="$DATASET" tf_destroy "$WORK_DIR"
info "SLOs destroyed."

info "Step 7: Verifying the SLOs are gone..."
assert_deleted_via_tf "$WORK_DIR"

info "=== dash0_slo budgeting methods roundtrip test PASSED ==="
