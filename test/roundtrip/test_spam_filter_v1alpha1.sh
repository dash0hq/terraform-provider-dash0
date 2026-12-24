#!/usr/bin/env bash
# Roundtrip test for dash0_spam_filter (v1alpha1 shape).
#
# Steps:
#   1. Create the resource via Terraform
#   2. Verify it exists via dash0 CLI
#   3. Update a field and re-apply via Terraform
#   4. Re-apply without changes (idempotency)
#   4b. Disable via dash0.com/enabled: "false", verify via CLI, idempotency
#   4c. Omit the annotation, verify the filter is enabled again, idempotency
#   5. Destroy the resource via Terraform
#   6. Verify deletion via Terraform

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
source "${SCRIPT_DIR}/common.sh"

WORK_DIR="$(mktemp -d)"
trap 'rm -rf "$WORK_DIR"' EXIT

info "=== Roundtrip test: dash0_spam_filter (v1alpha1) ==="
info "Working directory: ${WORK_DIR}"
info "Dataset: ${DATASET}"

# ---------------------------------------------------------------------------
# Step 0: Write provider configuration
# ---------------------------------------------------------------------------
write_provider_tf "$WORK_DIR"

# ---------------------------------------------------------------------------
# Step 1: Create spam filter
# ---------------------------------------------------------------------------
info "Step 1: Creating spam filter via Terraform..."

cat > "${WORK_DIR}/spam_filter.yaml" <<'YAMLEOF'
apiVersion: v1alpha1
kind: Dash0SpamFilter
metadata:
  name: Drop noisy health checks
  annotations:
    dash0.com/enabled: "true"
spec:
  labels:
    - roundtrip:terraform
    - shared
  contexts:
    - log
  filter:
    - key: "k8s.namespace.name"
      operator: "is"
      value: "kube-system"
YAMLEOF

cat > "${WORK_DIR}/main.tf" <<'EOF'
resource "dash0_spam_filter" "test" {
  dataset          = var.dataset
  spam_filter_yaml = file("${path.module}/spam_filter.yaml")
}

variable "dataset" {
  type = string
}

output "origin" {
  value = dash0_spam_filter.test.origin
}
EOF

tf_init "$WORK_DIR"
TF_VAR_dataset="$DATASET" tf_apply "$WORK_DIR"

ORIGIN="$(TF_VAR_dataset="$DATASET" tf_output "$WORK_DIR" origin)"
info "Created spam filter with origin: ${ORIGIN}"

# ---------------------------------------------------------------------------
# Step 2: Verify via dash0 CLI
# ---------------------------------------------------------------------------
info "Step 2: Verifying spam filter exists via dash0 CLI..."

CLI_OUTPUT="$(dash0 -X spam-filters get "$ORIGIN" --dataset "$DATASET" -o yaml 2>&1)" \
  || fail "dash0 CLI could not find spam filter ${ORIGIN}"
echo "$CLI_OUTPUT"

echo "$CLI_OUTPUT" | grep -q "kube-system" \
  || fail "CLI output does not contain expected spam filter content"

info "Step 2b: Verifying YAML equivalence..."
assert_yaml_equivalent "${WORK_DIR}/spam_filter.yaml" "$CLI_OUTPUT"
info "YAML equivalence check PASSED."

# ---------------------------------------------------------------------------
# Step 3: Update and re-apply
# ---------------------------------------------------------------------------
info "Step 3: Updating spam filter (adding a second filter condition)..."

cat > "${WORK_DIR}/spam_filter.yaml" <<'YAMLEOF'
apiVersion: v1alpha1
kind: Dash0SpamFilter
metadata:
  name: Drop noisy health checks (updated)
  annotations:
    dash0.com/enabled: "true"
spec:
  labels:
    - roundtrip:terraform-updated
    - shared
  contexts:
    - log
  filter:
    - key: "k8s.namespace.name"
      operator: "is"
      value: "kube-system"
    - key: "k8s.pod.name"
      operator: "starts_with"
      value: "health-check-"
YAMLEOF

TF_VAR_dataset="$DATASET" tf_apply "$WORK_DIR"
info "Spam filter updated."

# Verify updated values via CLI
CLI_OUTPUT="$(dash0 -X spam-filters get "$ORIGIN" --dataset "$DATASET" -o yaml 2>&1)"
echo "$CLI_OUTPUT" | grep -q "health-check-" \
  || fail "CLI output does not reflect the update"
info "Update verified via CLI."

# ---------------------------------------------------------------------------
# Step 4: Idempotency — re-apply without changes
# ---------------------------------------------------------------------------
info "Step 4: Re-applying without changes (idempotency test)..."
assert_idempotent "$WORK_DIR"

# ---------------------------------------------------------------------------
# Step 4b/4c: Disable the filter, then re-enable it by omitting the annotation
# ---------------------------------------------------------------------------
info "Step 4b: Disabling the spam filter via dash0.com/enabled: \"false\"..."

cat > "${WORK_DIR}/spam_filter.yaml" <<'YAMLEOF'
apiVersion: v1alpha1
kind: Dash0SpamFilter
metadata:
  name: Drop noisy health checks (updated)
  annotations:
    dash0.com/enabled: "false"
spec:
  labels:
    - roundtrip:terraform-updated
    - shared
  contexts:
    - log
  filter:
    - key: "k8s.namespace.name"
      operator: "is"
      value: "kube-system"
    - key: "k8s.pod.name"
      operator: "starts_with"
      value: "health-check-"
YAMLEOF

assert_plan_has_changes "$WORK_DIR" "disabling the filter"
TF_VAR_dataset="$DATASET" tf_apply "$WORK_DIR"
assert_spam_filter_enabled_via_cli "$ORIGIN" false
assert_idempotent "$WORK_DIR"
info "Spam filter disabled."

info "Step 4c: Omitting dash0.com/enabled re-enables the spam filter..."

cat > "${WORK_DIR}/spam_filter.yaml" <<'YAMLEOF'
apiVersion: v1alpha1
kind: Dash0SpamFilter
metadata:
  name: Drop noisy health checks (updated)
spec:
  labels:
    - roundtrip:terraform-updated
    - shared
  contexts:
    - log
  filter:
    - key: "k8s.namespace.name"
      operator: "is"
      value: "kube-system"
    - key: "k8s.pod.name"
      operator: "starts_with"
      value: "health-check-"
YAMLEOF

assert_plan_has_changes "$WORK_DIR" "re-enabling the filter"
TF_VAR_dataset="$DATASET" tf_apply "$WORK_DIR"
assert_spam_filter_enabled_via_cli "$ORIGIN" true
assert_idempotent "$WORK_DIR"
info "Spam filter re-enabled."

# ---------------------------------------------------------------------------
# Step 5: Destroy
# ---------------------------------------------------------------------------
info "Step 5: Destroying spam filter via Terraform..."
TF_VAR_dataset="$DATASET" tf_destroy "$WORK_DIR"
info "Spam filter destroyed."

# ---------------------------------------------------------------------------
# Step 6: Verify deletion via Terraform
# ---------------------------------------------------------------------------
info "Step 6: Verifying spam filter is gone..."
assert_deleted_via_tf "$WORK_DIR"

info "=== dash0_spam_filter (v1alpha1) roundtrip test PASSED ==="
