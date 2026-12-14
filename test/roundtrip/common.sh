#!/usr/bin/env bash
# Common utilities for roundtrip tests.

set -euo pipefail

# ---------------------------------------------------------------------------
# Credentials are passed as environment variables by run_all.sh / Docker.
# For OAuth-enabled profiles DASH0_AUTH_TOKEN may be empty; the provider
# loads the token from the mounted CLI config directory instead.
# ---------------------------------------------------------------------------
: "${DASH0_API_URL:?Environment variable DASH0_API_URL must be set}"
: "${DASH0_AUTH_TOKEN:=}"
: "${DASH0_DATASET:=default}"
: "${DASH0_PROVIDER_PROFILE:=}"
: "${DASH0_OTLP_URL:=}"
export DASH0_API_URL DASH0_AUTH_TOKEN DASH0_DATASET DASH0_PROVIDER_PROFILE DASH0_OTLP_URL

# Use OpenTofu (tofu) as Terraform CLI.
TF="tofu"

# A fixed dataset name so we don't litter the real default dataset.
DATASET="${DASH0_DATASET}"

# ---------------------------------------------------------------------------
# Colour helpers
# ---------------------------------------------------------------------------
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Colour

info()  { echo -e "${GREEN}[INFO]${NC}  $*"; }
warn()  { echo -e "${YELLOW}[WARN]${NC}  $*"; }
fail()  { echo -e "${RED}[FAIL]${NC}  $*"; exit 1; }

# skip_known_gap <what> <reason line>... — prints the skip banner and exits 77,
# which run_all.sh counts separately.
skip_known_gap() {
  local what="$1" line
  shift
  echo ""
  echo "############################################################################"
  echo "## SKIPPED — this test did NOT run:"
  echo "##   ${what}"
  echo "##"
  for line in "$@"; do
    echo "## ${line}"
  done
  echo "## This is a KNOWN COVERAGE GAP, not a pass."
  echo "############################################################################"
  echo ""
  exit 77 # skip: counted separately by run_all.sh
}

# is_tombstone — reads an asset JSON on stdin. Exits 0 when it is a soft-delete
# tombstone (dash0.com/deleted-at set), 1 when it is live, 2 when it does not parse.
is_tombstone() {
  python3 -c '
import json, sys
try:
    doc = json.load(sys.stdin)
except Exception as exc:
    print("could not parse the GET response: %s" % exc, file=sys.stderr)
    sys.exit(2)
annotations = (doc.get("metadata") or {}).get("annotations") or {}
sys.exit(0 if annotations.get("dash0.com/deleted-at") else 1)
'
}

# ---------------------------------------------------------------------------
# Terraform helpers
# ---------------------------------------------------------------------------

# Write the provider configuration into the given working directory.
# Usage: write_provider_tf <dir>
#
# Empty values for DASH0_API_URL, DASH0_AUTH_TOKEN, DASH0_PROVIDER_PROFILE, or
# DASH0_OTLP_URL omit the corresponding attribute from the generated provider
# block, so callers can compose configurations that exercise the
# env-vars-only or profile-only code paths. DASH0_OTLP_URL is inert for every
# test except the actions test (test_actions.sh), which is the only one that
# sets it.
write_provider_tf() {
  local dir="$1"
  {
    cat <<EOF
terraform {
  required_providers {
    dash0 = {
      source  = "dash0hq/dash0"
      version = "0.0.1"
    }
  }
}

provider "dash0" {
EOF
    if [[ -n "${DASH0_API_URL}" ]];          then printf '  url        = "%s"\n' "${DASH0_API_URL}";          fi
    if [[ -n "${DASH0_AUTH_TOKEN}" ]];       then printf '  auth_token = "%s"\n' "${DASH0_AUTH_TOKEN}";       fi
    if [[ -n "${DASH0_PROVIDER_PROFILE}" ]]; then printf '  profile    = "%s"\n' "${DASH0_PROVIDER_PROFILE}"; fi
    if [[ -n "${DASH0_OTLP_URL}" ]];         then printf '  otlp_url   = "%s"\n' "${DASH0_OTLP_URL}";         fi
    echo "}"
  } > "${dir}/provider.tf"
}

# Run tofu init with the local mirror.
tf_init() {
  local dir="$1"
  (
    cd "$dir"
    cat > .terraformrc <<TFRC
provider_installation {
  filesystem_mirror {
    path    = "${HOME}/terraform-provider-mirror"
    include = ["registry.opentofu.org/dash0hq/*"]
  }
  direct {
    exclude = ["registry.opentofu.org/dash0hq/*"]
  }
}
TFRC
    TF_CLI_CONFIG_FILE="${dir}/.terraformrc" $TF init -input=false
  )
}

tf_apply() {
  local dir="$1"
  (cd "$dir" && TF_CLI_CONFIG_FILE="${dir}/.terraformrc" $TF apply -auto-approve -input=false)
}

tf_destroy() {
  local dir="$1"
  (cd "$dir" && TF_CLI_CONFIG_FILE="${dir}/.terraformrc" $TF destroy -auto-approve -input=false)
}

tf_output() {
  local dir="$1" name="$2"
  (cd "$dir" && TF_CLI_CONFIG_FILE="${dir}/.terraformrc" $TF output -raw "$name" 2>/dev/null)
}

tf_import() {
  local dir="$1" address="$2" id="$3"
  (cd "$dir" && TF_CLI_CONFIG_FILE="${dir}/.terraformrc" $TF import -input=false "$address" "$id")
}

tf_state_show() {
  local dir="$1" address="$2"
  (cd "$dir" && TF_CLI_CONFIG_FILE="${dir}/.terraformrc" $TF state show "$address")
}

tf_state_rm() {
  local dir="$1" address="$2"
  (cd "$dir" && TF_CLI_CONFIG_FILE="${dir}/.terraformrc" $TF state rm "$address")
}

# tf_output_json <work_dir> <output_name>
#
# Like tf_output, but for outputs that are not plain strings (maps, lists),
# returned as their raw JSON encoding.
tf_output_json() {
  local dir="$1" name="$2"
  (cd "$dir" && TF_CLI_CONFIG_FILE="${dir}/.terraformrc" $TF output -json "$name" 2>/dev/null)
}

tf_plan_detailed_exitcode() {
  local dir="$1"
  (cd "$dir" && TF_CLI_CONFIG_FILE="${dir}/.terraformrc" $TF plan -detailed-exitcode -input=false)
}

# ---------------------------------------------------------------------------
# Real Terraform helpers, for actions.
#
# Terraform actions (`dash0_log_event`, `dash0_deployment_event`) are a
# Terraform 1.14+ feature; OpenTofu does not implement the `action` block, so
# tests that exercise actions cannot use $TF ("tofu") above and instead run
# against the real `terraform` binary and its own filesystem-mirror namespace
# (registry.terraform.io, vs. tofu's registry.opentofu.org).
# ---------------------------------------------------------------------------

TERRAFORM="terraform"

# Run terraform init with the local mirror (registry.terraform.io namespace).
tf_actions_init() {
  local dir="$1"
  (
    cd "$dir"
    cat > .terraformrc <<TFRC
provider_installation {
  filesystem_mirror {
    path    = "${HOME}/terraform-provider-mirror"
    include = ["registry.terraform.io/dash0hq/*"]
  }
  direct {
    exclude = ["registry.terraform.io/dash0hq/*"]
  }
}
TFRC
    TF_CLI_CONFIG_FILE="${dir}/.terraformrc" $TERRAFORM init -input=false
  )
}

# Invoke a standalone action, e.g. tf_actions_invoke "$dir" action.dash0_log_event.test
tf_actions_invoke() {
  local dir="$1" address="$2"
  (cd "$dir" && TF_CLI_CONFIG_FILE="${dir}/.terraformrc" $TERRAFORM apply -invoke="$address" -auto-approve -input=false)
}

# require_terraform_actions_support [min_version]
#
# Fails fast with an actionable message when $TERRAFORM is missing, too old,
# or not actually Terraform, instead of letting `terraform init`/`plan`
# surface a confusing "Unsupported block type" error further down. Actions
# require Terraform 1.14+; OpenTofu does not implement the `action` block at
# all, at any version.
require_terraform_actions_support() {
  local min_version="${1:-1.14.0}"

  local actual_version
  actual_version="$($TERRAFORM version -json 2>/dev/null | python3 -c 'import json,sys; print(json.load(sys.stdin)["terraform_version"])' 2>/dev/null)" \
    || fail "Could not determine the '${TERRAFORM}' binary's version via '${TERRAFORM} version -json'. Actions require Terraform ${min_version}+ — is 'terraform' on PATH the real HashiCorp binary (not an OpenTofu shim, which does not implement actions at all)?"

  python3 -c "
import sys
def parse(v): return tuple(int(p) for p in v.split('.')[:3])
sys.exit(0 if parse('${actual_version}') >= parse('${min_version}') else 1)
" || fail "Terraform ${actual_version} found on PATH, but actions require ${min_version}+ (OpenTofu does not implement the 'action' block at all, at any version)."

  info "Terraform ${actual_version} supports actions (>= ${min_version})."
}

# ---------------------------------------------------------------------------
# YAML semantic equivalence check.
# ---------------------------------------------------------------------------

# assert_yaml_equivalent <uploaded_file> <cli_yaml_string>
#
# Parses both YAMLs, strips server-managed fields (origin, dataset, version
# labels, top-level id, etc.), and does a deep structural comparison.
# Fails the test with a diff if they are not equivalent.
assert_yaml_equivalent() {
  local uploaded_file="$1"
  local cli_yaml="$2"
  local downloaded_file
  downloaded_file="$(mktemp)"
  printf '%s\n' "$cli_yaml" > "$downloaded_file"

  python3 - "$uploaded_file" "$downloaded_file" <<'PYEOF'
import sys, copy, json, yaml, difflib

# Server-managed label keys to ignore when comparing metadata.
STRIP_LABEL_KEYS = {
    "dash0.com/origin",
    "dash0.com/dataset",
    "dash0.com/version",
}

# Top-level keys that exist only client-side and are not returned by the server.
SKIP_TOP_KEYS = {"apiVersion"}

def is_empty(val):
    """Return True if val is an empty container ({}, [], None)."""
    return val is None or val == {} or val == []

def _sort_key(d):
    """Produce a stable sort key for a dict by serializing it to JSON."""
    return json.dumps(d, sort_keys=True, default=str)

def _sort_dict_lists(expected, actual):
    """Sort two lists of dicts by a stable key so positional comparison works
    regardless of the order the server returns them in."""
    return sorted(expected, key=_sort_key), sorted(actual, key=_sort_key)

def is_subset(expected, actual, path=""):
    """Check that every field in `expected` is present and equal in `actual`.

    Server-added fields in `actual` that are not in `expected` are ignored.
    Empty containers in expected that are missing from actual are tolerated.
    Returns a list of (path, expected_value, actual_value) mismatches.
    """
    diffs = []

    if isinstance(expected, dict) and isinstance(actual, dict):
        for key in expected:
            # Skip client-only top-level keys (e.g. apiVersion).
            if not path and key in SKIP_TOP_KEYS:
                continue
            # Skip server-managed label/annotation keys.
            if path.endswith(".metadata.labels") and key in STRIP_LABEL_KEYS:
                continue
            if path.endswith(".metadata.annotations") and key in STRIP_LABEL_KEYS:
                continue
            child_path = f"{path}.{key}" if path else key
            if key not in actual:
                # Tolerate empty containers that the server omits.
                if not is_empty(expected[key]):
                    diffs.append((child_path, expected[key], "<missing>"))
            else:
                diffs.extend(is_subset(expected[key], actual[key], child_path))
    elif isinstance(expected, list) and isinstance(actual, list):
        if len(expected) != len(actual):
            diffs.append((path + "[]", f"len={len(expected)}", f"len={len(actual)}"))
        else:
            # Sort lists of dicts by a stable key to handle non-deterministic
            # server ordering (e.g. permissions returned in arbitrary order).
            e_list, a_list = expected, actual
            if (
                e_list
                and all(isinstance(x, dict) for x in e_list)
                and all(isinstance(x, dict) for x in a_list)
            ):
                e_list, a_list = _sort_dict_lists(e_list, a_list)
            for i, (e, a) in enumerate(zip(e_list, a_list)):
                diffs.extend(is_subset(e, a, f"{path}[{i}]"))
    else:
        # Scalar comparison — compare as strings to handle int/str mismatches
        # (e.g. YAML may parse "2" as int 2).
        if str(expected) != str(actual):
            diffs.append((path, expected, actual))

    return diffs

# ── Load both documents ───────────────────────────────────────────────────
with open(sys.argv[1]) as f:
    uploaded = yaml.safe_load(f)
with open(sys.argv[2]) as f:
    downloaded = yaml.safe_load(f)

if uploaded is None:
    print("ERROR: uploaded YAML is empty/null", file=sys.stderr)
    sys.exit(1)
if downloaded is None:
    print("ERROR: downloaded YAML is empty/null", file=sys.stderr)
    sys.exit(1)

diffs = is_subset(uploaded, downloaded)

if not diffs:
    sys.exit(0)

print("Uploaded fields not matching in downloaded resource:", file=sys.stderr)
for path, exp, act in diffs:
    print(f"  {path}: expected={exp!r}, got={act!r}", file=sys.stderr)
sys.exit(1)
PYEOF
  local rc=$?
  rm -f "$downloaded_file"
  return $rc
}

# ---------------------------------------------------------------------------
# Deletion verification with retry (handles eventual consistency).
# ---------------------------------------------------------------------------

# assert_deleted_via_cli <cli_command> <id> <dataset>
# e.g. assert_deleted_via_cli "dash0 synthetic-checks get" "$ORIGIN" "$DATASET"
#
# Retries up to 10 times with 3s delay. Succeeds if the CLI returns a non-zero
# exit code or output contains "not found".
assert_deleted_via_cli() {
  local cli_get_cmd="$1"
  local id="$2"
  local dataset="$3"
  local max_retries=10
  local delay=3

  for i in $(seq 1 "$max_retries"); do
    set +e
    local output
    output="$($cli_get_cmd "$id" --dataset "$dataset" -o yaml 2>&1)"
    local rc=$?
    set -e

    if [[ "$rc" -ne 0 ]] || echo "$output" | grep -qi "not found"; then
      info "Resource confirmed deleted via CLI (attempt ${i})."
      return 0
    fi

    if [[ "$i" -lt "$max_retries" ]]; then
      warn "Resource still exists via CLI (attempt ${i}/${max_retries}), retrying in ${delay}s..."
      sleep "$delay"
    fi
  done

  fail "Resource ${id} still returned by CLI after ${max_retries} attempts."
}

# dataset_get <slug>
#
# The dash0 CLI has no `datasets` command, so datasets are read through the raw
# API command. Datasets are organization-scoped, hence `--dataset ""` to skip
# the dataset query parameter. Prints the dataset JSON (valid YAML) and exits
# non-zero on 404.
dataset_get() {
  dash0 -X api "/api/datasets/$1" --dataset ""
}

# assert_dataset_deleted <slug>
#
# Dataset deletion is soft, but a soft-deleted dataset must answer 404 on GET.
# Succeeds only on a 404; any other failure (auth, network, 5xx) fails the test.
# Retries up to 10 times with 3s delay to tolerate eventual consistency.
assert_dataset_deleted() {
  local slug="$1"
  local max_retries=10
  local delay=3

  for i in $(seq 1 "$max_retries"); do
    # Only a 404 proves deletion; auth, network and 5xx failures must not pass.
    set +e
    local output
    output="$(dataset_get "$slug" 2>&1)"
    local rc=$?
    set -e

    if [[ "$rc" -ne 0 ]]; then
      if echo "$output" | grep -q "HTTP 404"; then
        info "Dataset confirmed deleted via API (attempt ${i})."
        return 0
      fi
      echo "$output"
      fail "Could not verify deletion of dataset ${slug}: API call failed with something other than 404 (exit ${rc})."
    fi
    if [[ "$i" -lt "$max_retries" ]]; then
      warn "Dataset still returned by API (attempt ${i}/${max_retries}), retrying in ${delay}s..."
      sleep "$delay"
    fi
  done

  fail "Dataset ${slug} still returned by API after ${max_retries} attempts."
}

# auth_token_preflight "<what did not run>"
#
# Skips loudly with exit code 77 (counted separately by run_all.sh) when the
# target API does not serve /api/auth-tokens yet (404) or the credential may not
# manage auth tokens (403: needs an admin or an unrestricted "*" token). Any
# other failure is a real failure.
auth_token_preflight() {
  local what="$1"
  local output rc
  set +e
  output="$(dash0 -X api "/api/auth-tokens" --dataset "" 2>&1)"
  rc=$?
  set -e

  if [[ "$rc" -eq 0 ]]; then
    info "Preflight: auth tokens API reachable with the configured credentials."
    return 0
  fi

  if echo "$output" | grep -qE '404|Not Found|403|Forbidden'; then
    echo ""
    echo "############################################################################"
    echo "## SKIPPED — this test did NOT run:"
    echo "##   ${what}"
    echo "##"
    echo "## The target API does not serve /api/auth-tokens yet (404), or the"
    echo "## configured DASH0_AUTH_TOKEN may not manage auth tokens (403)."
    echo "## This is a KNOWN COVERAGE GAP, not a pass."
    echo "############################################################################"
    echo ""
    exit 77 # skip: counted separately by run_all.sh
  fi

  echo "$output" | sed -E 's/"token": *"[^"]*"/"token":"<redacted>"/g'
  fail "Preflight 'GET /api/auth-tokens' failed for an unexpected reason (exit ${rc})."
}

# custom_skill_preflight <what>
#
# Skips loudly with exit code 77 (counted separately by run_all.sh) when the
# bundled dash0 CLI has no `agent0 skills` command yet (dash0hq/dash0-cli#337).
custom_skill_preflight() {
  local what="$1"
  if dash0 -X agent0 skills --help >/dev/null 2>&1; then
    info "Preflight: dash0 CLI supports 'agent0 skills'."
    return 0
  fi
  echo ""
  echo "############################################################################"
  echo "## SKIPPED — this test did NOT run:"
  echo "##   ${what}"
  echo "##"
  echo "## The bundled dash0 CLI has no 'agent0 skills' command yet."
  echo "## This is a KNOWN COVERAGE GAP, not a pass."
  echo "############################################################################"
  echo ""
  exit 77 # skip: counted separately by run_all.sh
}

# auth_token_get <id-or-origin>
#
# The dash0 CLI has no auth-token command, so auth tokens are read through the
# raw API command. Auth tokens are organization-scoped, hence `--dataset ""`.
# Prints the auth token JSON (valid YAML) with spec.token removed so the secret
# never reaches the logs, and exits non-zero on 404.
auth_token_get() {
  local out
  out="$(dash0 -X api "/api/auth-tokens/$1" --dataset "")" || return 1
  printf '%s' "$out" | python3 -c "
import json, sys
doc = json.load(sys.stdin)
doc.get('spec', {}).pop('token', None)
print(json.dumps(doc))
"
}

# assert_auth_token_deleted <id>
#
# Succeeds only on a 404 from GET /api/auth-tokens/<id>; any other failure
# (auth, network, 5xx) fails the test. Retries up to 10 times with 3s delay.
assert_auth_token_deleted() {
  local id="$1"
  local max_retries=10
  local delay=3

  for i in $(seq 1 "$max_retries"); do
    set +e
    local output
    output="$(auth_token_get "$id" 2>&1)"
    local rc=$?
    set -e

    if [[ "$rc" -ne 0 ]]; then
      if echo "$output" | grep -q "HTTP 404"; then
        info "Auth token confirmed deleted via API (attempt ${i})."
        return 0
      fi
      echo "$output"
      fail "Could not verify deletion of auth token ${id}: API call failed with something other than 404 (exit ${rc})."
    fi
    if [[ "$i" -lt "$max_retries" ]]; then
      warn "Auth token still returned by API (attempt ${i}/${max_retries}), retrying in ${delay}s..."
      sleep "$delay"
    fi
  done

  fail "Auth token ${id} still returned by API after ${max_retries} attempts."
}

# sampling_rule_preflight "<what did not run>"
#
# Skips loudly with exit code 77 (counted separately by run_all.sh) when the
# configured credential may not manage sampling rules (403: creating one needs
# the admin role). Any other failure is a real failure.
sampling_rule_preflight() {
  local what="$1"
  local output rc
  set +e
  output="$(dash0 -X api "/api/sampling-rules" --dataset "$DATASET" 2>&1)"
  rc=$?
  set -e

  if [[ "$rc" -eq 0 ]]; then
    info "Preflight: sampling rules API reachable with the configured credentials."
    return 0
  fi

  if echo "$output" | grep -qE '403|Forbidden'; then
    echo ""
    echo "############################################################################"
    echo "## SKIPPED — this test did NOT run:"
    echo "##   ${what}"
    echo "##"
    echo "## The configured DASH0_AUTH_TOKEN may not manage sampling rules (403);"
    echo "## creating a sampling rule requires the admin role."
    echo "## This is a KNOWN COVERAGE GAP, not a pass."
    echo "############################################################################"
    echo ""
    echo "Preflight command output was:"
    echo "$output"
    echo ""
    exit 77 # skip: counted separately by run_all.sh
  fi

  echo "$output"
  fail "Preflight 'GET /api/sampling-rules' failed for an unexpected reason (exit ${rc})."
}

# sampling_rule_get <origin-or-id> <dataset>
#
# The dash0 CLI has no sampling-rules command, so sampling rules are read
# through the raw API command. Prints the sampling rule JSON (valid YAML) and
# exits non-zero on 404.
sampling_rule_get() {
  dash0 -X api "/api/sampling-rules/$1" --dataset "$2"
}

# assert_sampling_rule_deleted <origin-or-id> <dataset>
#
# Sampling rule deletes are hard, so a deleted rule answers 404 on GET.
# Succeeds only on a 404; any other failure (auth, network, 5xx) fails the test.
# Retries up to 10 times with 3s delay to tolerate eventual consistency.
assert_sampling_rule_deleted() {
  local id="$1"
  local dataset="$2"
  local max_retries=10
  local delay=3

  for i in $(seq 1 "$max_retries"); do
    set +e
    local output
    output="$(sampling_rule_get "$id" "$dataset" 2>&1)"
    local rc=$?
    set -e

    if [[ "$rc" -ne 0 ]]; then
      if echo "$output" | grep -q "HTTP 404"; then
        info "Sampling rule confirmed deleted via API (attempt ${i})."
        return 0
      fi
      echo "$output"
      fail "Could not verify deletion of sampling rule ${id}: API call failed with something other than 404 (exit ${rc})."
    fi
    if [[ "$i" -lt "$max_retries" ]]; then
      warn "Sampling rule still returned by API (attempt ${i}/${max_retries}), retrying in ${delay}s..."
      sleep "$delay"
    fi
  done

  fail "Sampling rule ${id} still returned by API after ${max_retries} attempts."
}

# assert_deleted_via_tf <work_dir>
#
# After destroy, verifies that tofu plan shows the resource needs to be created
# (exit code 2 = changes needed). This confirms the server-side state is clean
# from the provider's perspective.
assert_deleted_via_tf() {
  local dir="$1"
  set +e
  TF_VAR_dataset="$DATASET" tf_plan_detailed_exitcode "$dir"
  local exit_code=$?
  set -e

  if [[ "$exit_code" -eq 2 ]]; then
    info "Resource confirmed deleted (Terraform plans to re-create it)."
  elif [[ "$exit_code" -eq 0 ]]; then
    fail "Terraform shows no changes after destroy — resource may not have been deleted."
  else
    fail "Terraform plan failed with exit code ${exit_code} after destroy."
  fi
}

# ---------------------------------------------------------------------------
# Idempotency check with retry (handles eventual consistency).
# ---------------------------------------------------------------------------

# assert_idempotent <work_dir> [max_retries] [delay]
#
# Runs `tofu plan -detailed-exitcode` and expects exit code 0 (no changes).
# Retries up to max_retries times (default 5) with delay seconds (default 3)
# between attempts to tolerate eventual consistency of server-managed fields
# like permissions that are stored separately and enriched on retrieval.
assert_idempotent() {
  local dir="$1"
  local max_retries="${2:-5}"
  local delay="${3:-3}"

  for i in $(seq 1 "$max_retries"); do
    set +e
    TF_VAR_dataset="$DATASET" tf_plan_detailed_exitcode "$dir"
    local exit_code=$?
    set -e

    if [[ "$exit_code" -eq 0 ]]; then
      info "Idempotency check PASSED: no changes detected (attempt ${i})."
      return 0
    elif [[ "$exit_code" -eq 2 ]]; then
      if [[ "$i" -lt "$max_retries" ]]; then
        warn "Idempotency check detected changes (attempt ${i}/${max_retries}), retrying in ${delay}s..."
        sleep "$delay"
      else
        fail "Idempotency check FAILED: Terraform detected changes on a no-op re-apply (after ${max_retries} attempts)."
      fi
    else
      fail "Idempotency check ERROR: tofu plan exited with code ${exit_code}."
    fi
  done
}

# Runs `tofu plan -detailed-exitcode` and expects exit code 2 (changes pending).
# Usage: assert_plan_has_changes <dir> <description of the expected change>
assert_plan_has_changes() {
  local dir="$1" what="$2"
  set +e
  TF_VAR_dataset="$DATASET" tf_plan_detailed_exitcode "$dir" >/dev/null
  local exit_code=$?
  set -e
  [[ "$exit_code" -eq 2 ]] \
    || fail "Expected tofu plan to report changes for ${what}, got exit code ${exit_code}."
}

# Proves that an imported asset's custom labels are in state and compared:
# the exported YAML must carry metadata.labels.custom.<key> = <value>, and a
# configuration without the custom labels must then plan a change. The YAML
# file is restored before returning.
# Usage: assert_imported_custom_labels <dir> <yaml file> <key> <value>
assert_imported_custom_labels() {
  local dir="$1" yaml_file="$2" key="$3" value="$4"
  local original="${yaml_file}.with-custom-labels"

  python3 - "$yaml_file" "$key" "$value" <<'PYEOF' \
    || fail "The exported YAML does not carry metadata.labels.custom.${key}=${value}; the API or CLI dropped it."
import sys, yaml
path, key, value = sys.argv[1:4]
with open(path) as f:
    doc = yaml.safe_load(f)
custom = ((doc.get("metadata") or {}).get("labels") or {}).get("custom") or {}
sys.exit(0 if str(custom.get(key)) == value else 1)
PYEOF

  cp "$yaml_file" "$original"
  python3 - "$yaml_file" <<'PYEOF'
import sys, yaml
path = sys.argv[1]
with open(path) as f:
    doc = yaml.safe_load(f)
doc["metadata"]["labels"].pop("custom")
with open(path, "w") as f:
    yaml.safe_dump(doc, f, sort_keys=False)
PYEOF

  assert_plan_has_changes "$dir" "removing the imported custom labels from the configuration"
  mv "$original" "$yaml_file"
  info "Imported custom labels are in state and compared."
}

# Polls a `list -o json` command until the asset with the given identifier is
# no longer listed, tolerating the list endpoint's caching lag. Only a listing
# that proves the asset is absent counts as deleted. These are retried, and
# fail the test after 10 attempts:
#   - a failed list call;
#   - output that is not a JSON list of objects (an empty `{}` included);
#   - a full page, when the command passes `--limit N` and N items come back,
#     because the asset could be on a later page;
#   - a non-empty list in which no item carries the identifier field at all,
#     which means the response changed shape rather than lost the asset.
# The same rules as assert_tsa_deleted_via_list.
# Usage: assert_gone_from_list <what> <identifier> <match> <list command...>
#   match: id             the item's top-level `id` (check rules)
#          extensions-id  `metadata.dash0Extensions.id` (dashboards)
#          labels         `metadata.labels` `dash0.com/origin` or `dash0.com/id`
assert_gone_from_list() {
  local what="$1" target="$2" match="$3"
  shift 3
  local listing list_rc state page_limit=0 prev=""
  for arg in "$@"; do
    [[ "$prev" == "--limit" ]] && page_limit="$arg"
    prev="$arg"
  done
  for i in $(seq 1 10); do
    state="list-failed"
    set +e
    listing="$("$@")"
    list_rc=$?
    if [[ $list_rc -eq 0 ]]; then
      state="$(printf '%s' "$listing" | python3 -c '
import json, sys

target, match, page_limit = sys.argv[1], sys.argv[2], int(sys.argv[3])

def identifiers(item):
    metadata = item.get("metadata")
    metadata = metadata if isinstance(metadata, dict) else {}
    if match == "id":
        return {item["id"]} if "id" in item else set()
    if match == "extensions-id":
        extensions = metadata.get("dash0Extensions")
        if isinstance(extensions, dict) and "id" in extensions:
            return {extensions["id"]}
        return set()
    labels = metadata.get("labels")
    labels = labels if isinstance(labels, dict) else {}
    return {labels[k] for k in ("dash0.com/origin", "dash0.com/id") if k in labels}

try:
    items = json.load(sys.stdin)
except Exception:
    print("unparseable")
    sys.exit()
if not isinstance(items, list) or not all(isinstance(it, dict) for it in items):
    print("not-a-list-of-objects")
    sys.exit()
if page_limit and len(items) >= page_limit:
    print("full-page")
    sys.exit()
found = [identifiers(it) for it in items]
if any(target in ids for ids in found):
    print("listed")
elif items and not any(found):
    print("no-identifiers")
else:
    print("gone")
' "$target" "$match" "$page_limit")"
      [[ -n "$state" ]] || state="check-failed"
    fi
    set -e

    if [[ "$state" == "gone" ]]; then
      info "Server-side deletion confirmed via list (attempt ${i})."
      return 0
    fi
    if [[ $i -lt 10 ]]; then
      if [[ "$state" == "listed" ]]; then
        warn "${what} still in list (attempt ${i}/10), retrying in 3s..."
      else
        warn "The listing cannot confirm the ${what} deletion (${state}, attempt ${i}/10), retrying in 3s..."
      fi
      sleep 3
    fi
  done
  fail "${what} '${target}' was not confirmed deleted after 10 attempts (last result: ${state})"
}

# Fails unless the dash0 CLI reports the given dash0.com/enabled value for a
# spam filter.
# Usage: assert_spam_filter_enabled_via_cli <origin> <true|false>
assert_spam_filter_enabled_via_cli() {
  local origin="$1" expected="$2"
  local cli_output
  cli_output="$(dash0 -X spam-filters get "$origin" --dataset "$DATASET" -o yaml 2>&1)"
  echo "$cli_output" | grep -Eq "dash0.com/enabled: \"?${expected}\"?$" \
    || fail "Expected dash0.com/enabled: ${expected} via CLI, got:\n${cli_output}"
}

# ---------------------------------------------------------------------------
# YAML equivalence check with retry (handles eventual consistency).
# ---------------------------------------------------------------------------

# assert_yaml_equivalent_eventually <uploaded_file> <cli_command> <id> <dataset> [max_retries] [delay]
#
# Fetches the resource via CLI and checks YAML equivalence against the uploaded
# file. Retries on failure to tolerate eventual consistency (e.g., permissions
# not yet enriched in the API response).
assert_yaml_equivalent_eventually() {
  local uploaded_file="$1"
  local cli_cmd="$2"
  local id="$3"
  local dataset="$4"
  local max_retries="${5:-5}"
  local delay="${6:-3}"

  for i in $(seq 1 "$max_retries"); do
    local cli_output
    cli_output="$($cli_cmd get "$id" --dataset "$dataset" -o yaml 2>&1)" \
      || fail "CLI could not find resource ${id}"

    set +e
    assert_yaml_equivalent "$uploaded_file" "$cli_output"
    local rc=$?
    set -e

    if [[ "$rc" -eq 0 ]]; then
      info "YAML equivalence check PASSED (attempt ${i})."
      return 0
    fi

    if [[ "$i" -lt "$max_retries" ]]; then
      warn "YAML equivalence check failed (attempt ${i}/${max_retries}), retrying in ${delay}s..."
      sleep "$delay"
    else
      echo "$cli_output"
      fail "Uploaded and downloaded YAMLs are not equivalent (after ${max_retries} attempts)."
    fi
  done
}

# ---------------------------------------------------------------------------
# Log record verification via `dash0 logs query`, with retry.
# ---------------------------------------------------------------------------

# assert_log_record_via_cli <dataset> <filter> <grep_pattern> [max_retries] [delay]
#
# Polls `dash0 logs query` with the given filter (e.g. "service.name is foo")
# until output containing grep_pattern (case-insensitive) appears, tolerating
# OTLP ingestion/indexing lag. Used to confirm delivery of log events and
# deployment events sent by the dash0_log_event / dash0_deployment_event
# actions, which have no state to read back via the API.
#
# Passes --precision disabled: the server's default "adaptive" sampling mode
# can skip a real match on a narrow per-run filter like ours, which made this
# check flaky. "disabled" trades query speed (irrelevant on our 30m window)
# for returning every matching record deterministically.
assert_log_record_via_cli() {
  local dataset="$1" filter="$2" grep_pattern="$3"
  local max_retries="${4:-10}" delay="${5:-3}"

  for i in $(seq 1 "$max_retries"); do
    set +e
    local output
    output="$(dash0 logs query --dataset "$dataset" --filter "$filter" --from now-30m \
      --precision disabled \
      --column time --column "otel.event.name" --column body -o csv --skip-header 2>&1)"
    set -e

    if echo "$output" | grep -qi -- "$grep_pattern"; then
      info "Log record confirmed via CLI (attempt ${i})."
      echo "$output"
      return 0
    fi

    if [[ "$i" -lt "$max_retries" ]]; then
      warn "Log record matching '${grep_pattern}' not yet visible via CLI (attempt ${i}/${max_retries}), retrying in ${delay}s..."
      sleep "$delay"
    fi
  done

  echo "$output"
  fail "Log record matching filter '${filter}' and pattern '${grep_pattern}' not found via CLI after ${max_retries} attempts."
}

# ---------------------------------------------------------------------------
# Cleanup helper — removes a temp directory on EXIT.
# Usage: at the top of each test:  WORK_DIR=$(mktemp -d) ; trap "rm -rf $WORK_DIR" EXIT
# ---------------------------------------------------------------------------

# ---------------------------------------------------------------------------
# tsa_preflight — guards the time series aggregation tests.
#
# Every time series aggregation API endpoint requires the organization-admin
# role, which is stricter than any other asset kind in this suite. Rather than
# turning the whole suite red on one under-privileged credential, skip loudly
# with exit code 77, which run_all.sh counts and names separately so it can
# never read as a pass.
#
# Any other failure (unknown command, network, 5xx) is a real failure.
#
# Usage: tsa_preflight "<what did not run>"
# ---------------------------------------------------------------------------
tsa_preflight() {
  local what="$1"
  local output rc
  set +e
  output="$(dash0 time-series-aggregations list --dataset "$DATASET" -o json 2>&1)"
  rc=$?
  set -e

  if [[ "$rc" -eq 0 ]]; then
    info "Preflight: TSA API reachable with the configured credentials."
    return 0
  fi

  if echo "$output" | grep -qiE 'admin role within organization|organization-admin'; then
    echo ""
    echo "############################################################################"
    echo "## SKIPPED — this test did NOT run:"
    echo "##   ${what}"
    echo "##"
    echo "## The configured DASH0_AUTH_TOKEN lacks the ORGANIZATION-ADMIN role,"
    echo "## which every time series aggregation API endpoint requires."
    echo "##"
    echo "## This is a KNOWN COVERAGE GAP, not a pass. It has NOT been exercised"
    echo "## against the real Dash0 API by this run."
    echo "##"
    echo "## Do not fix this by escalating the shared roundtrip token — it drives"
    echo "## every other test in this suite. Use a separate, TSA-only credential."
    echo "############################################################################"
    echo ""
    echo "Preflight command output was:"
    echo "$output"
    echo ""
    exit 77 # skip: counted separately by run_all.sh
  fi

  echo "$output"
  fail "Preflight 'dash0 time-series-aggregations list' failed for a reason other than missing permissions (exit ${rc})."
}

# ---------------------------------------------------------------------------
# assert_tsa_deleted_via_list — confirms a time series aggregation is gone.
#
# Time series aggregation deletes are soft: `get` by origin returns 200 with a
# `dash0.com/deleted-at` annotation rather than a 404, so a get-based check
# would never fire. `list` does exclude tombstones, so it is the only CLI signal
# that actually proves server-side deletion.
#
# Note this deliberately does NOT use assert_deleted_via_tf: that helper only
# runs `terraform plan` against the state `tf_destroy` just emptied, which
# always reports a pending create and therefore passes whether or not the
# server deleted anything.
#
# Usage: assert_tsa_deleted_via_list "<origin>" "<dataset>"
# ---------------------------------------------------------------------------
assert_tsa_deleted_via_list() {
  local origin="$1"
  local dataset="$2"
  local gone=""
  local i listing stderr_file cli_rc cli_stderr found
  # Overridable so the helper's own negative tests do not sleep through the
  # full retry budget; real tests always use the default.
  local attempts="${TSA_DELETED_LIST_ATTEMPTS:-10}"

  for i in $(seq 1 "$attempts"); do
    # The CLI call is captured and checked on its own. Folding it into a
    # pipeline would make its failure indistinguishable from "the aggregation
    # is absent": common.sh runs under `set -o pipefail`, which `set +e` does
    # not disable, so a failed list — an expired token, a 5xx, or exactly the
    # 403 this asset kind raises without organization-admin — would surface as
    # a non-zero pipeline status and read as proof of deletion. That is the
    # same unfailable-assertion class this helper exists to replace.
    #
    # stderr is kept separate rather than merged with 2>&1: a warning printed
    # by an otherwise successful call would corrupt the JSON.
    #
    # The scratch file is read into a variable and deleted in the same breath,
    # before anything can call `fail`. A RETURN trap would not cover that: fail
    # exits the shell rather than returning, so the trap never runs. An EXIT
    # trap is not an option either, since every caller already registers one to
    # clean up its own work directory and the second would replace the first.
    stderr_file="$(mktemp)"
    set +e
    listing="$(dash0 time-series-aggregations list --dataset "$dataset" -o json --limit 500 2>"$stderr_file")"
    cli_rc=$?
    set -e
    cli_stderr="$(cat "$stderr_file")"
    rm -f "$stderr_file"

    if [[ $cli_rc -ne 0 ]]; then
      fail "Could not verify deletion of '${origin}': 'dash0 time-series-aggregations list' failed (exit ${cli_rc}): ${cli_stderr}"
    fi

    # 0 = still present, 1 = definitively absent, 2 = could not decide.
    set +e
    printf '%s' "$listing" | python3 -c '
import json, sys
try:
    data = json.load(sys.stdin)
except Exception as exc:
    print("could not parse list output: %s" % exc, file=sys.stderr)
    sys.exit(2)
items = data.get("items", data) if isinstance(data, dict) else data
if not isinstance(items, list):
    print("unexpected list payload shape: %r" % type(items), file=sys.stderr)
    sys.exit(2)
if len(items) >= 500:
    print("list returned a full page (>=500); absence is not provable", file=sys.stderr)
    sys.exit(2)
target = sys.argv[1]
# Tolerant per item, strict about the payload as a whole.
#
# Per item: a record we cannot read is skipped, not fatal. Failing on the first
# one would let a single foreign aggregation in the dataset break every TSA
# delete assertion, including runs whose own record is perfectly readable.
#
# Payload-wide: absence only means something if the origin label was found at
# all. A page that exposes none of them has changed shape — the key renamed or
# moved — and under a per-item-only check every aggregation would read as
# deleted. That is the silent pass this helper exists to prevent, so it is
# undecidable (exit 2) instead.
try:
    present = False
    saw_origin_key = False
    for it in items:
        if not isinstance(it, dict):
            raise TypeError("list item is %s, not an object" % type(it).__name__)
        metadata = it.get("metadata")
        if not isinstance(metadata, dict):
            continue
        labels = metadata.get("labels")
        if not isinstance(labels, dict):
            continue
        if "dash0.com/origin" not in labels:
            continue
        saw_origin_key = True
        if labels["dash0.com/origin"] == target:
            present = True
            break
except Exception as exc:
    print("unexpected item shape: %s" % exc, file=sys.stderr)
    sys.exit(2)
if not present and items and not saw_origin_key:
    print("no item exposed the dash0.com/origin label; absence is not provable", file=sys.stderr)
    sys.exit(2)
sys.exit(0 if present else 1)
' "$origin"
    found=$?
    set -e

    if [[ $found -eq 2 ]]; then
      fail "Could not verify deletion of '${origin}': the list response could not be interpreted."
    fi
    if [[ $found -eq 1 ]]; then
      info "Server-side deletion confirmed via list (attempt ${i})."
      gone="yes"
      break
    fi
    if [[ $i -lt $attempts ]]; then
      warn "Aggregation still in list (attempt ${i}/${attempts}), retrying in 3s..."
      sleep 3
    fi
  done

  [[ "$gone" == "yes" ]] || fail "Time series aggregation '${origin}' still returned by list after ${attempts} attempts"
}

# ---------------------------------------------------------------------------
# AWS metric scrape config helpers.
#
# The dash0 CLI has no command for AWS metric scrape configs, so they are
# read and written through its raw API command. The config is addressed by the
# AWS integration id alone; the integration decides the dataset, hence
# `--dataset ""`. There is one config per integration and no way to create a
# throwaway integration from a test, so the tests reuse the integration in
# DASH0_AWS_INTEGRATION_ID and restore its original config when they finish.
# ---------------------------------------------------------------------------

AWS_INTEGRATION_ID="${DASH0_AWS_INTEGRATION_ID:-}"

# aws_scrape_preflight <what>
#
# Skips with exit code 77 when DASH0_AWS_INTEGRATION_ID is unset.
aws_scrape_preflight() {
  aws_integration_preflight "$1" "metric scrape config"
}

# aws_integration_preflight <what> <asset>
#
# Skips with exit code 77 when DASH0_AWS_INTEGRATION_ID is unset. <asset> names
# what the test overwrites on the integration, e.g. "metric scrape config".
aws_integration_preflight() {
  if [[ -z "$AWS_INTEGRATION_ID" ]]; then
    skip_known_gap "$1" \
      "Set DASH0_AWS_INTEGRATION_ID to the id of an AWS integration whose" \
      "$2 the test may overwrite (it is restored afterwards)."
  fi
}

# aws_scrape_get — prints the integration's scrape config JSON.
aws_scrape_get() {
  dash0 -X api "/api/aws-metric-scrape-configs/${AWS_INTEGRATION_ID}" --dataset ""
}

# aws_scrape_put <json_file> — replaces the integration's scrape config.
aws_scrape_put() {
  dash0 -X api PUT "/api/aws-metric-scrape-configs/${AWS_INTEGRATION_ID}" --dataset "" -f "$1" >/dev/null
}

# aws_scrape_clear — clears the integration's scrape config.
aws_scrape_clear() {
  dash0 -X api DELETE "/api/aws-metric-scrape-configs/${AWS_INTEGRATION_ID}" --dataset "" >/dev/null
}

# aws_scrape_field <python-expression over doc> — evaluates it against the
# current config, e.g. aws_scrape_field "doc['metadata'].get('labels', {}).get('dash0.com/origin', '')".
aws_scrape_field() {
  aws_scrape_get | python3 -c "import json, sys; doc = json.load(sys.stdin); print($1)"
}

# aws_scrape_save <file> — saves the spec of the current config, so that
# aws_scrape_restore can put it back when the test ends.
aws_scrape_save() {
  aws_scrape_get | aws_spec_only > "$1"
}

# aws_spec_only — reads an AWS integration asset JSON on stdin and prints it
# with empty metadata, ready to be PUT back.
aws_spec_only() {
  python3 -c "
import json, sys
doc = json.load(sys.stdin)
json.dump({'apiVersion': doc['apiVersion'], 'kind': doc['kind'], 'metadata': {}, 'spec': doc['spec']}, sys.stdout)
"
}

# aws_scrape_restore <file> — puts back a config saved by aws_scrape_save, or
# clears the config when the saved one had no namespaces.
aws_scrape_restore() {
  if python3 -c "import json, sys; sys.exit(0 if json.load(open('$1'))['spec'].get('namespaces') else 1)"; then
    aws_scrape_put "$1"
  else
    aws_scrape_clear
  fi
}

# assert_aws_scrape_cleared — the config must have no origin and no namespaces.
assert_aws_scrape_cleared() {
  local state
  state="$(aws_scrape_field "(doc['metadata'].get('labels') or {}).get('dash0.com/origin', '') + '|' + str(len(doc['spec'].get('namespaces') or []))")"
  [[ "$state" == "|0" ]] || fail "Expected a cleared scrape config, got origin|namespaces = ${state}"
  info "Scrape config confirmed cleared via the API."
}

# ---------------------------------------------------------------------------
# Signal-to-metrics helpers.
#
# The dash0 CLI has no signal-to-metrics command, so rules are read through the
# raw API command (`dash0 -X api`).
# ---------------------------------------------------------------------------

# signal_to_metrics_preflight "<what did not run>"
#
# Skips loudly with exit code 77 (counted separately by run_all.sh) when the
# configured credential may not manage signal-to-metrics rules (403). Any other
# failure is a real failure.
signal_to_metrics_preflight() {
  local what="$1"
  local output rc
  set +e
  output="$(dash0 -X api "/api/signal-to-metrics" --dataset "$DATASET" 2>&1)"
  rc=$?
  set -e

  if [[ "$rc" -eq 0 ]]; then
    info "Preflight: signal-to-metrics API reachable with the configured credentials."
    return 0
  fi

  if echo "$output" | grep -qE '403|Forbidden'; then
    echo ""
    echo "############################################################################"
    echo "## SKIPPED — this test did NOT run:"
    echo "##   ${what}"
    echo "##"
    echo "## The configured DASH0_AUTH_TOKEN may not manage signal-to-metrics"
    echo "## rules (403)."
    echo "## This is a KNOWN COVERAGE GAP, not a pass."
    echo "############################################################################"
    echo ""
    echo "Preflight command output was:"
    echo "$output"
    echo ""
    exit 77 # skip: counted separately by run_all.sh
  fi

  echo "$output"
  fail "Preflight 'GET /api/signal-to-metrics' failed for an unexpected reason (exit ${rc})."
}

# signal_to_metrics_get <origin-or-id> <dataset>
#
# Prints the rule JSON (valid YAML). A soft-deleted rule is still printed, with
# a dash0.com/deleted-at annotation; only a rule that is gone entirely exits
# non-zero (404).
signal_to_metrics_get() {
  dash0 -X api "/api/signal-to-metrics/$1" --dataset "$2"
}

# assert_signal_to_metrics_deleted <origin-or-id> <dataset>
#
# Signal-to-metrics deletes are soft: a deleted rule answers GET with 200 and a
# dash0.com/deleted-at annotation. Succeeds on that tombstone or on a 404; a
# live rule, or any other failure (auth, network, 5xx), fails the test.
# Retries up to 10 times with 3s delay to tolerate eventual consistency.
assert_signal_to_metrics_deleted() {
  local id="$1"
  local dataset="$2"
  local max_retries=10
  local delay=3
  local i output rc

  for i in $(seq 1 "$max_retries"); do
    set +e
    output="$(signal_to_metrics_get "$id" "$dataset" 2>&1)"
    rc=$?
    set -e

    if [[ "$rc" -ne 0 ]]; then
      if echo "$output" | grep -q "HTTP 404"; then
        info "Signal-to-metrics rule confirmed deleted via API: 404 (attempt ${i})."
        return 0
      fi
      echo "$output"
      fail "Could not verify deletion of signal-to-metrics rule ${id}: API call failed with something other than 404 (exit ${rc})."
    fi

    set +e
    printf '%s' "$output" | is_tombstone
    rc=$?
    set -e
    if [[ "$rc" -eq 0 ]]; then
      info "Signal-to-metrics rule confirmed deleted via API: tombstone (attempt ${i})."
      return 0
    fi
    if [[ "$rc" -eq 2 ]]; then
      echo "$output"
      fail "Could not verify deletion of signal-to-metrics rule ${id}: unreadable GET response."
    fi
    if [[ "$i" -lt "$max_retries" ]]; then
      warn "Signal-to-metrics rule still live (attempt ${i}/${max_retries}), retrying in ${delay}s..."
      sleep "$delay"
    fi
  done

  fail "Signal-to-metrics rule ${id} still live after ${max_retries} attempts."
}

# ---------------------------------------------------------------------------
# Generative AI evaluation helpers.
# ---------------------------------------------------------------------------

# eval_get <origin-or-id> <dataset>
#
# Prints the eval JSON (valid YAML). A soft-deleted eval is still printed, with
# a dash0.com/deleted-at annotation; only an eval that is gone entirely exits
# non-zero (404).
eval_get() {
  dash0 -X evals get "$1" --dataset "$2" -o json
}

# assert_eval_deleted <origin-or-id> <dataset>
#
# Eval deletes are soft. Succeeds on a tombstone (dash0.com/deleted-at) or a
# 404; a live eval, or any other failure, fails the test. Retries up to 10
# times with 3s delay to tolerate eventual consistency.
assert_eval_deleted() {
  local id="$1" dataset="$2"
  local i output rc

  for i in $(seq 1 10); do
    set +e
    output="$(eval_get "$id" "$dataset" 2>&1)"
    rc=$?
    set -e

    if [[ "$rc" -ne 0 ]]; then
      if echo "$output" | grep -q "status: 404"; then
        info "Eval confirmed deleted via API: 404 (attempt ${i})."
        return 0
      fi
      echo "$output"
      fail "Could not verify deletion of eval ${id}: API call failed with something other than 404 (exit ${rc})."
    fi

    if printf '%s' "$output" | is_tombstone; then
      info "Eval confirmed deleted via API: tombstone (attempt ${i})."
      return 0
    fi
    warn "Eval still live (attempt ${i}/10), retrying in 3s..."
    sleep 3
  done

  fail "Eval ${id} still live after 10 attempts."
}

# ---------------------------------------------------------------------------
# AWS log-group policy helpers.
#
# The dash0 CLI in the test image has no command for log-group policies yet,
# so they are read and written through its raw API command. Like scrape
# configs, a policy is addressed by the AWS integration id alone, and the
# tests reuse the integration in DASH0_AWS_INTEGRATION_ID and restore its
# original policy when they finish. Every fixture matches a tag value no log
# group carries and every delete keeps forwarding, so no log group changes.
# ---------------------------------------------------------------------------

AWS_LGP_PATH="/api/aws-log-group-instrumentation-policies/${AWS_INTEGRATION_ID}"

# aws_lgp_get — prints the policy JSON, including a deletion tombstone. Fails
# when the integration never had a policy.
aws_lgp_get() {
  dash0 -X api "$AWS_LGP_PATH" --dataset ""
}

# aws_lgp_put <json_file> — creates or replaces the policy.
aws_lgp_put() {
  dash0 -X api PUT "$AWS_LGP_PATH" --dataset "" -f "$1"
}

# aws_lgp_delete — deletes the policy and keeps forwarding its log groups.
aws_lgp_delete() {
  dash0 -X api DELETE "${AWS_LGP_PATH}?disposition=keep" --dataset "" >/dev/null
}

# aws_lgp_field <python-expression over doc>
aws_lgp_field() {
  aws_lgp_get | python3 -c "import json, sys; doc = json.load(sys.stdin); print($1)"
}

# aws_lgp_state — prints active, deleted, or none.
aws_lgp_state() {
  local doc rc
  if ! doc="$(aws_lgp_get 2>&1)"; then
    [[ "$doc" == *"status: 404"* ]] && { echo none; return 0; }
    echo "$doc" >&2
    return 1
  fi
  set +e
  printf '%s' "$doc" | is_tombstone
  rc=$?
  set -e
  case "$rc" in
    0) echo deleted ;;
    1) echo active ;;
    *) return 1 ;;
  esac
}

# aws_lgp_spec_with_origin — like aws_spec_only, but keeps the
# dash0.com/origin label so a restore gives the policy back to its owner.
aws_lgp_spec_with_origin() {
  python3 -c "
import json, sys
doc = json.load(sys.stdin)
origin = (doc['metadata'].get('labels') or {}).get('dash0.com/origin', '')
metadata = {'labels': {'dash0.com/origin': origin}} if origin else {}
json.dump({'apiVersion': doc['apiVersion'], 'kind': doc['kind'], 'metadata': metadata, 'spec': doc['spec']}, sys.stdout)
"
}

# aws_lgp_preflight <what> <save_file>
#
# Skips with exit code 77 when DASH0_AWS_INTEGRATION_ID is unset or the
# integration has not reported log-group instrumentation support, which only
# its CloudFormation stack can provide. Otherwise saves the current policy and
# its origin to <save_file> (empty when there is none) for aws_lgp_restore and
# deletes the policy, keeping forwarding: the server rejects a write whose
# origin differs from an active policy's, but accepts it over a tombstone.
# <save_file> exists only while aws_lgp_restore has something to undo.
aws_lgp_preflight() {
  local what="$1" save="$2" reason=""
  aws_integration_preflight "$what" "log-group policy"
  local state
  state="$(aws_lgp_state)" || fail "Could not read the log-group policy of ${AWS_INTEGRATION_ID}"
  if [[ "$state" == "active" ]]; then
    aws_lgp_get | aws_lgp_spec_with_origin > "${save}.tmp" \
      || fail "Could not save the log-group policy of ${AWS_INTEGRATION_ID}"
  else
    : > "${save}.tmp"
  fi
  mv "${save}.tmp" "$save"
  # Probe with the policy that is already there, or a policy that matches nothing.
  local probe="${save}.probe" out
  if [[ -s "$save" ]]; then
    cp "$save" "$probe"
  else
    aws_lgp_fixture_json "never-matches-probe" > "$probe"
  fi
  if ! out="$(aws_lgp_put "$probe" 2>&1)"; then
    if [[ "$out" == *"has not reported log-group instrumentation support"* ]]; then
      reason="Integration ${AWS_INTEGRATION_ID} has not reported log-group instrumentation support. Point DASH0_AWS_INTEGRATION_ID at an integration whose stack enables it."
    else
      echo "$out"
      fail "Probe PUT of the log-group policy of ${AWS_INTEGRATION_ID} failed"
    fi
  fi
  rm -f "$probe"
  if [[ -n "$reason" ]]; then
    rm -f "$save"
    skip_known_gap "$what" "$reason"
  fi
  aws_lgp_delete || fail "Could not delete the log-group policy of ${AWS_INTEGRATION_ID}"
}

# aws_lgp_fixture_json <tag value> — a policy matching only log groups tagged
# dash0-roundtrip=<tag value>.
aws_lgp_fixture_json() {
  cat <<JSONEOF
{"apiVersion": "dash0.com/v1alpha1", "kind": "Dash0AwsLogGroupInstrumentationPolicy", "metadata": {},
 "spec": {"onNoLongerMatching": "keep", "rules": [{"conditions": [
   {"key": "dash0.cloud.tags.dash0-roundtrip", "operator": "is", "value": "$1"}]}]}}
JSONEOF
}

# aws_lgp_restore <save_file> — deletes an active policy (keeping forwarding),
# then puts back the policy saved by aws_lgp_preflight, if there was one.
aws_lgp_restore() {
  local state
  state="$(aws_lgp_state)" || return 1
  # Deleting first lets the saved origin replace a test policy's without a conflict.
  if [[ "$state" == "active" ]]; then
    aws_lgp_delete || return 1
  fi
  if [[ -s "$1" ]]; then
    aws_lgp_put "$1" >/dev/null || return 1
  fi
}

# assert_aws_lgp_deleted_with <disposition> — the policy must be a tombstone
# deleted with that disposition.
assert_aws_lgp_deleted_with() {
  local doc got="not deleted"
  doc="$(aws_lgp_get)" || fail "Could not read the log-group policy of ${AWS_INTEGRATION_ID}"
  if printf '%s' "$doc" | is_tombstone; then
    got="$(printf '%s' "$doc" | python3 -c "import json, sys; print((json.load(sys.stdin)['metadata'].get('annotations') or {}).get('dash0.com/deletion-disposition', ''))")"
  fi
  [[ "$got" == "$1" ]] || fail "Expected a policy deleted with disposition '$1', got '${got}'"
  info "Policy confirmed deleted with disposition $1 via the API."
}
