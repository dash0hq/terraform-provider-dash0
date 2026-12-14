#!/usr/bin/env bash
# Roundtrip test for a dash0_check_rule threshold of 0 (GitHub issue #224).
# A rule whose expression uses $__threshold needs the 0, so it must survive
# create, import with -generate-config-out, update, and drift detection.
# Runs once for dash0-threshold-critical and once for dash0-threshold-degraded.

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source=common.sh
source "${SCRIPT_DIR}/common.sh"

RUN_ID="$(date +%s)-$(printf '%05d' "$RANDOM")"
WORK_ROOT="$(mktemp -d)"
LIVE_ORIGINS=()

cleanup() {
  local origin
  for origin in "${LIVE_ORIGINS[@]+"${LIVE_ORIGINS[@]}"}"; do
    warn "Deleting check rule ${origin} created by this run..."
    dash0 check-rules delete "$origin" --dataset "$DATASET" --force \
      || warn "Could not delete check rule ${origin}. Delete it by hand."
  done
  rm -rf "$WORK_ROOT"
}
trap cleanup EXIT

forget_origin() {
  local keep=() origin
  for origin in "${LIVE_ORIGINS[@]+"${LIVE_ORIGINS[@]}"}"; do
    [[ "$origin" == "$1" ]] || keep+=("$origin")
  done
  LIVE_ORIGINS=("${keep[@]+"${keep[@]}"}")
}

# assert_api_thresholds <origin> <expected thresholds JSON> <expected expression substring>
assert_api_thresholds() {
  local origin="$1" expected="$2" expr="$3"
  dash0 check-rules get "$origin" --dataset "$DATASET" -o json | python3 -c '
import json, sys
rule = json.load(sys.stdin)
expected, expr = json.loads(sys.argv[1]), sys.argv[2]
thresholds = {k: v for k, v in (rule.get("thresholds") or {}).items() if k in ("failed", "degraded")}
if thresholds != expected:
    sys.exit("API thresholds are %s, expected %s" % (json.dumps(thresholds), json.dumps(expected)))
if expr not in rule.get("expression", ""):
    sys.exit("API expression %r does not contain %r" % (rule.get("expression"), expr))
print("API thresholds %s, expression %r" % (json.dumps(thresholds), rule["expression"]))
' "$expected" "$expr" || fail "API state of check rule ${origin} is not as expected"
}

run_case() {
  local tier="$1" api_field="$2" other_tier="$3"
  local alert="roundtrip-zero-${tier}-${RUN_ID}"
  local create_dir="${WORK_ROOT}/${tier}-create" import_dir="${WORK_ROOT}/${tier}-import"
  local expected="{\"${api_field}\": 0}"
  mkdir -p "$create_dir" "$import_dir"

  info "=== Case: dash0-threshold-${tier}: \"0\" (alert ${alert}) ==="

  # Step 1: create via Terraform.
  info "Step 1: Creating check rule via Terraform..."
  write_provider_tf "$create_dir"
  cat > "${create_dir}/check_rule.yaml" <<YAMLEOF
apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: roundtrip-zero-threshold
spec:
  groups:
    - name: RoundtripZeroThreshold
      interval: 1m0s
      rules:
        - alert: ${alert}
          expr: vector(1) > \$__threshold
          annotations:
            summary: "Zero threshold roundtrip test"
            dash0-threshold-${tier}: "0"
YAMLEOF
  cat > "${create_dir}/main.tf" <<'EOF'
resource "dash0_check_rule" "test" {
  dataset         = var.dataset
  check_rule_yaml = file("${path.module}/check_rule.yaml")
}

variable "dataset" {
  type = string
}

output "origin" {
  value = dash0_check_rule.test.origin
}
EOF
  tf_init "$create_dir"
  TF_VAR_dataset="$DATASET" tf_apply "$create_dir"
  local origin
  origin="$(TF_VAR_dataset="$DATASET" tf_output "$create_dir" origin)"
  [[ -n "$origin" ]] || fail "No origin in Terraform output"
  LIVE_ORIGINS+=("$origin")
  info "Created check rule with origin: ${origin}"
  assert_api_thresholds "$origin" "$expected" "vector(1) > \$__threshold"

  # Step 2: plan shows no changes.
  info "Step 2: Plan after create..."
  assert_idempotent "$create_dir"

  # Step 3: hand the rule to a second configuration through generated config.
  info "Step 3: Importing with -generate-config-out..."
  (cd "$create_dir" && TF_CLI_CONFIG_FILE="${create_dir}/.terraformrc" $TF state rm dash0_check_rule.test)
  write_provider_tf "$import_dir"
  cat > "${import_dir}/main.tf" <<EOF
import {
  to = dash0_check_rule.adopted
  id = "${DATASET},${origin}"
}
EOF
  tf_init "$import_dir"
  (cd "$import_dir" && TF_CLI_CONFIG_FILE="${import_dir}/.terraformrc" $TF plan -input=false -generate-config-out=generated.tf) \
    || fail "tofu plan -generate-config-out failed"
  info "Generated config:"
  cat "${import_dir}/generated.tf"
  python3 - "${import_dir}/generated.tf" "$tier" "$other_tier" <<'PYEOF' || fail "Generated config does not keep the zero threshold"
import re, sys
text, tier, other = open(sys.argv[1]).read(), sys.argv[2], sys.argv[3]
# The YAML sits in an HCL string or heredoc, so quotes may be escaped.
if not re.search(r'dash0-threshold-%s: \\?"0\\?"' % tier, text):
    sys.exit('dash0-threshold-%s: "0" is missing from the generated config' % tier)
if "dash0-threshold-%s" % other in text:
    sys.exit("dash0-threshold-%s should not be in the generated config" % other)
print('Generated config keeps dash0-threshold-%s: "0"' % tier)
PYEOF

  # Step 4: apply the import, plan shows no changes.
  info "Step 4: Applying the import..."
  TF_VAR_dataset="$DATASET" tf_apply "$import_dir"
  assert_idempotent "$import_dir"

  # Step 5: change the expression in the generated config and apply.
  info "Step 5: Changing the expression and applying..."
  sed -i 's/vector(1) > /vector(2) > /' "${import_dir}/generated.tf"
  grep -q 'vector(2) > ' "${import_dir}/generated.tf" || fail "Could not edit the expression in generated.tf"
  TF_VAR_dataset="$DATASET" tf_apply "$import_dir" \
    || fail "Applying an expression change on a rule with a zero threshold failed"
  assert_api_thresholds "$origin" "$expected" "vector(2) > \$__threshold"
  assert_idempotent "$import_dir"

  # Step 6: removing the annotation from config must show drift.
  info "Step 6: Removing the annotation from config..."
  cp "${import_dir}/generated.tf" "${import_dir}/generated.tf.orig"
  python3 - "${import_dir}/generated.tf" "$tier" <<'PYEOF'
import re, sys
path, tier = sys.argv[1], sys.argv[2]
text = open(path).read()
# Heredoc form: drop the whole line. Quoted form: drop the escaped "\n  key: \"0\"".
edited = re.sub(r'(?m)^[ \t]*dash0-threshold-%s: "0"\n' % tier, "", text)
edited = re.sub(r'\\n\s*dash0-threshold-%s: \\"0\\"' % tier, "", edited)
if edited == text:
    sys.exit("could not remove dash0-threshold-%s from %s" % (tier, path))
open(path, "w").write(edited)
PYEOF
  assert_plan_has_changes "$import_dir" "a removed dash0-threshold-${tier}: \"0\" annotation"
  info "Drift detected for the removed annotation."
  mv "${import_dir}/generated.tf.orig" "${import_dir}/generated.tf"

  # Step 7: destroy and verify deletion.
  info "Step 7: Destroying..."
  TF_VAR_dataset="$DATASET" tf_destroy "$import_dir"
  # get keeps serving a deleted rule for a while; list drops it promptly.
  assert_gone_from_list "Check rule" "$origin" id \
    dash0 check-rules list --dataset "$DATASET" -o json --all
  forget_origin "$origin"

  info "=== Case dash0-threshold-${tier}: \"0\" PASSED ==="
}

info "=== Roundtrip test: dash0_check_rule zero thresholds ==="
info "Dataset: ${DATASET}"

run_case critical failed degraded
run_case degraded degraded critical

info "=== dash0_check_rule zero threshold roundtrip test PASSED ==="
