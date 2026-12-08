# Manage a Dash0 dataset declaratively. A dataset is an isolated slice of
# telemetry with its own retention, privacy, and ingestion settings.
# Datasets are organization-level resources (no dataset scope).
#
# The dataset slug is optional. Set it in spec.slug or
# metadata.labels."dash0.com/id" (when both are set, they must match). Without
# a slug, Dash0 derives it from metadata.name on create ("My Staging" becomes
# "my-staging"). The slug cannot change: changing a configured slug destroys
# and re-creates the dataset.
#
# Destroying the resource soft-deletes the dataset. Dashboards, views, check
# rules, synthetic checks, recording rules, SLOs, time series aggregations and
# signal-to-metrics rules are kept for 30 days; applying the same slug within
# that time restores them.
# Spam filters are not restored. After 30 days the dataset, its permissions and
# those assets are removed. Telemetry is removed as its retention expires.
#
# spec.permissions replaces the user and team grants on the dataset. Omit it to
# leave the grants as they are. An empty list does not remove grants.
# A grant names one of three permission levels with these exact actions:
#   view:     [dataset:read]
#   edit:     [dataset:read, dataset:write]
#   maintain: [dataset:read, dataset:write, dataset:delete]
# Dash0 stores a level as its full set of actions, and the plan shows no change
# for it. Dash0 stores maintain on a Terraform-managed dataset without
# dataset:write. Any other list of actions is stored as written and cannot
# include dataset:write.
resource "dash0_dataset" "staging" {
  dataset_yaml = <<-YAML
apiVersion: dash0.com/v1alpha1
kind: Dash0Dataset
metadata:
  name: Staging
  labels:
    dash0.com/id: staging
spec:
  retention:
    traces: 30d
    logs: 60d
  privacy:
    ipAddresses:
      endUser:
        storage: anonymize
    geoLocation:
      endUser:
        storage: up_to_country
    redaction:
      cardholderData:
        enabled: true
      genAi:
        conversation: redact
        toolCalls: disabled
        errors: disabled
  permissions:
    # teamId is the id of a team, for example dash0_team.backend.id, or
    # data.dash0_team.payments.id for a team that Terraform does not manage.
    - teamId: team_01h455vb4pex5vsknk084sn02q
      actions: [dataset:read, dataset:write]
    - userId: user_01ABCDEF
      actions: [dataset:read]
YAML
}

# The dataset slug, for use as the `dataset` of other resources.
output "staging_dataset_slug" {
  value = dash0_dataset.staging.id
}

# You can also load the YAML definition from a file:
#
# resource "dash0_dataset" "staging" {
#   dataset_yaml = file("${path.module}/datasets/staging.yaml")
# }
