#!/usr/bin/env bash
# Run all roundtrip tests inside a Docker container.
#
# Usage: ./test/roundtrip/run_all.sh [test_name.sh ...]
#
# Examples:
#   ./test/roundtrip/run_all.sh                    # run all tests
#   ./test/roundtrip/run_all.sh test_dashboard.sh   # run one test
#
# Prerequisites:
#   - Docker must be running
#   - The dash0 CLI must be configured with an active profile (~/.dash0/)

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
REPO_DIR="$(cd "${SCRIPT_DIR}/../.." && pwd)"

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[0;33m'
NC='\033[0m'

IMAGE_NAME="dash0-roundtrip-tests"

# ---------------------------------------------------------------------------
# Resolve credentials first (fail fast before expensive Docker build).
# Prefer env vars, fall back to dash0 CLI active profile.
# OAuth-enabled profiles store a short-lived access token that may be expired;
# in that case we mount the config dir so the provider can refresh it.
# ---------------------------------------------------------------------------
MOUNT_DASH0_CONFIG=""
if [[ -n "${DASH0_API_URL:-}" && -n "${DASH0_AUTH_TOKEN:-}" ]]; then
  DASH0_DATASET="${DASH0_DATASET:-default}"
  DASH0_OTLP_URL="${DASH0_OTLP_URL:-}"
  echo "Using credentials from environment variables."
elif [[ -f ~/.dash0/activeProfile && -f ~/.dash0/profiles.json ]]; then
  ACTIVE_PROFILE="$(cat ~/.dash0/activeProfile)"
  PROFILE_JSON="$(python3 -c "
import json
profiles = json.load(open('$HOME/.dash0/profiles.json'))['profiles']
p = next(p for p in profiles if p['name'] == '$ACTIVE_PROFILE')
print(json.dumps(p['configuration']))
")"
  DASH0_API_URL="$(echo  "$PROFILE_JSON" | python3 -c 'import json,sys; print(json.load(sys.stdin)["apiUrl"])')"
  DASH0_AUTH_TOKEN="$(echo "$PROFILE_JSON" | python3 -c 'import json,sys; print(json.load(sys.stdin)["authToken"])')"
  DASH0_DATASET="$(echo  "$PROFILE_JSON" | python3 -c 'import json,sys; print(json.load(sys.stdin).get("dataset","default"))')"
  DASH0_OTLP_URL="$(echo "$PROFILE_JSON" | python3 -c 'import json,sys; print(json.load(sys.stdin).get("otlpUrl",""))')"

  # Detect OAuth-enabled profile. The access token may be expired; mount the
  # config directory into the container so the provider can refresh it.
  IS_OAUTH="$(echo "$PROFILE_JSON" | python3 -c 'import json,sys; cfg=json.load(sys.stdin); print("yes" if cfg.get("oauth") else "no")')"
  if [[ "$IS_OAUTH" == "yes" ]]; then
    DASH0_CONFIG_DIR="${DASH0_CONFIG_DIR:-$HOME/.dash0}"
    MOUNT_DASH0_CONFIG="-v ${DASH0_CONFIG_DIR}:/root/.dash0"
    # Clear the auth token so the provider loads it from the mounted profile
    # and can refresh it if expired.
    DASH0_AUTH_TOKEN=""
    echo "Using OAuth-enabled dash0 CLI profile: ${ACTIVE_PROFILE} (config dir mounted into container)"
  else
    echo "Using credentials from dash0 CLI profile: ${ACTIVE_PROFILE}"
  fi
else
  # In CI, fork PRs do not have access to repository secrets. Skip gracefully
  # instead of failing the build.
  if [[ -n "${CI:-}" ]]; then
    echo "WARNING: No credentials available (expected for fork PRs). Skipping roundtrip tests."
    exit 0
  fi
  echo "ERROR: Set DASH0_API_URL and DASH0_AUTH_TOKEN env vars, or configure a dash0 CLI profile." >&2
  echo "       In CI, ensure the repository secrets DASH0_API_URL and DASH0_AUTH_TOKEN are configured." >&2
  exit 1
fi

# ---------------------------------------------------------------------------
# Build the Docker image (provider + tools + test scripts).
# ---------------------------------------------------------------------------
echo ""
echo "Building Docker image (provider + test harness)..."
docker build \
  --load \
  -t "$IMAGE_NAME" \
  -f "${SCRIPT_DIR}/Dockerfile" \
  "$REPO_DIR"
echo ""

# ---------------------------------------------------------------------------
# Decide which tests to run.
# ---------------------------------------------------------------------------
if [[ $# -gt 0 ]]; then
  TESTS=("$@")
else
  TESTS=(
    # Harness self-check: stubs the CLI, needs no credentials, never skips.
    test_assert_tsa_deleted_via_list.sh
    test_provider_empty_attributes.sh
    test_provider_with_profile_attribute_and_env_overrides.sh
    test_check_rule.sh
    test_check_rule_zero_threshold.sh
    test_dashboard.sh
    test_recording_rule.sh
    test_synthetic_check.sh
    test_slo.sh
    test_slo_threshold.sh
    test_slo_budgeting_methods.sh
    test_slo_built_in_alert.sh
    test_view.sh
    test_notification_channel.sh
    test_spam_filter_v1alpha1.sh
    test_spam_filter_v1alpha2.sh
    test_spam_filter_concurrent.sh
    test_team.sh
    test_data_source_team.sh
    test_dataset.sh
    test_auth_token.sh
    test_time_series_aggregation.sh
    test_sampling_rule.sh
    test_signal_to_metrics.sh
    test_eval.sh
    test_telemetry_transformation_rule.sh
    test_aws_metric_scrape_config.sh
    test_aws_log_group_policy.sh
    test_custom_skill.sh
    test_import_check_rule.sh
    test_import_dashboard.sh
    test_import_notification_channel.sh
    test_import_recording_rule.sh
    test_import_slo.sh
    test_import_spam_filter.sh
    test_import_synthetic_check.sh
    test_import_team.sh
    test_import_dataset.sh
    test_import_auth_token.sh
    test_import_view.sh
    test_import_time_series_aggregation.sh
    test_import_sampling_rule.sh
    test_import_signal_to_metrics.sh
    test_import_eval.sh
    test_import_telemetry_transformation_rule.sh
    test_import_aws_metric_scrape_config.sh
    test_import_aws_log_group_policy.sh
    test_import_custom_skill.sh
    test_actions.sh
  )
fi

# ---------------------------------------------------------------------------
# Run each test in a fresh container.
# ---------------------------------------------------------------------------
PASSED=0
FAILED=0
FAILED_NAMES=()
# A test exits SKIP_EXIT_CODE when it cannot run at all: the time series
# aggregation tests when the credential lacks the organization-admin role, the
# sampling rule tests when the credential may not manage sampling rules, the
# signal-to-metrics and telemetry transformation tests when the credential
# lacks access to their rules, the auth token tests when the API does not serve /api/auth-tokens
# yet or the credential may not manage auth tokens, and the custom skill tests
# when the bundled dash0 CLI has no `agent0 skills` command yet, and the AWS
# tests when DASH0_AWS_INTEGRATION_ID is unset (the log-group policy tests also
# when that integration has not reported log-group instrumentation support). Skips are counted and named separately so they
# never read as passes in the summary.
SKIP_EXIT_CODE=77
SKIPPED=0
SKIPPED_NAMES=()
# Only these tests may skip. Any other script exiting 77 is treated as a
# failure, so a future test cannot go quiet by picking the same exit code.
SKIPPABLE_TESTS=(
  test_time_series_aggregation.sh
  test_import_time_series_aggregation.sh
  test_sampling_rule.sh
  test_import_sampling_rule.sh
  test_signal_to_metrics.sh
  test_import_signal_to_metrics.sh
  test_telemetry_transformation_rule.sh
  test_import_telemetry_transformation_rule.sh
  test_auth_token.sh
  test_import_auth_token.sh
  test_aws_metric_scrape_config.sh
  test_import_aws_metric_scrape_config.sh
  test_aws_log_group_policy.sh
  test_import_aws_log_group_policy.sh
  test_custom_skill.sh
  test_import_custom_skill.sh
)

for test in "${TESTS[@]}"; do
  echo "========================================================"
  echo "Running: ${test}"
  echo "========================================================"
  set +e
  # shellcheck disable=SC2086
  docker run --rm \
    -e DASH0_API_URL="$DASH0_API_URL" \
    -e DASH0_AUTH_TOKEN="${DASH0_AUTH_TOKEN:-}" \
    -e DASH0_DATASET="$DASH0_DATASET" \
    -e DASH0_OTLP_URL="${DASH0_OTLP_URL:-}" \
    -e DASH0_AWS_INTEGRATION_ID="${DASH0_AWS_INTEGRATION_ID:-}" \
    $MOUNT_DASH0_CONFIG \
    "$IMAGE_NAME" \
    "/tests/${test}"
  rc=$?
  set -e
  echo ""

  if [[ $rc -eq $SKIP_EXIT_CODE ]] && printf '%s\n' "${SKIPPABLE_TESTS[@]}" | grep -qxF "$test"; then
    SKIPPED=$((SKIPPED + 1))
    SKIPPED_NAMES+=("$test")
  elif [[ $rc -eq 0 ]]; then
    PASSED=$((PASSED + 1))
  else
    FAILED=$((FAILED + 1))
    FAILED_NAMES+=("$test")
  fi
done

echo "========================================================"
echo "RESULTS"
echo "========================================================"
echo -e "${GREEN}Passed: ${PASSED}${NC}"
echo -e "${RED}Failed: ${FAILED}${NC}"
echo -e "${YELLOW}Skipped: ${SKIPPED}${NC}"

if [[ ${#SKIPPED_NAMES[@]} -gt 0 ]]; then
  echo ""
  echo "Skipped tests (NOT run — coverage gap, not a pass):"
  for name in "${SKIPPED_NAMES[@]}"; do
    echo -e "  ${YELLOW}- ${name}${NC}"
  done
fi

if [[ ${#FAILED_NAMES[@]} -gt 0 ]]; then
  echo ""
  echo "Failed tests:"
  for name in "${FAILED_NAMES[@]}"; do
    echo -e "  ${RED}- ${name}${NC}"
  done
  exit 1
fi

echo ""
if [[ $SKIPPED -gt 0 ]]; then
  echo -e "${GREEN}All roundtrip tests that ran passed${NC}, but ${YELLOW}${SKIPPED} were skipped and did not run.${NC}"
  # Opt-in strictness: set ROUNDTRIP_REQUIRE_NO_SKIPS=1 (e.g. once CI has a
  # credential with the organization-admin role) to make a skip fail the run.
  # Gated on the value, not on presence: with -n, setting it to 0 to turn
  # strictness off would have turned it on.
  if [[ "${ROUNDTRIP_REQUIRE_NO_SKIPS:-0}" == "1" ]]; then
    echo -e "${RED}ROUNDTRIP_REQUIRE_NO_SKIPS is set: ${SKIPPED} skipped test(s) fail this run.${NC}" >&2
    exit 1
  fi
else
  echo -e "${GREEN}All roundtrip tests passed!${NC}"
fi
