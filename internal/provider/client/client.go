package client

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/hashicorp/terraform-plugin-log/tflog"

	dash0 "github.com/dash0hq/dash0-api-client-go"
)

// Client defines the interface for interacting with the Dash0 API.
// All methods use raw JSON strings for request/response bodies.
//
// The ResolveX methods translate a provider-generated origin into the
// server-assigned identifier (and, where applicable, the deep-link URL into
// the Dash0 web app). All are best-effort: when the asset cannot be located,
// they return empty strings and no error so callers can surface the result as
// optional metadata rather than failing the operation.
type Client interface {
	CreateDashboard(ctx context.Context, origin string, dashboardJSON string, dataset string) error
	GetDashboard(ctx context.Context, origin string, dataset string) (string, error)
	UpdateDashboard(ctx context.Context, origin string, dashboardJSON string, dataset string) error
	DeleteDashboard(ctx context.Context, origin string, dataset string) error
	ResolveDashboard(ctx context.Context, origin string, dataset string) (string, string, error)

	CreateSyntheticCheck(ctx context.Context, origin string, checkJSON string, dataset string) error
	GetSyntheticCheck(ctx context.Context, origin string, dataset string) (string, error)
	UpdateSyntheticCheck(ctx context.Context, origin string, checkJSON string, dataset string) error
	DeleteSyntheticCheck(ctx context.Context, origin string, dataset string) error
	ResolveSyntheticCheck(ctx context.Context, origin string, dataset string) (string, string, error)

	CreateView(ctx context.Context, origin string, viewJSON string, dataset string) error
	GetView(ctx context.Context, origin string, dataset string) (string, error)
	UpdateView(ctx context.Context, origin string, viewJSON string, dataset string) error
	DeleteView(ctx context.Context, origin string, dataset string) error
	ResolveView(ctx context.Context, origin string, dataset string) (string, string, error)

	CreateCheckRule(ctx context.Context, origin string, ruleYAML string, dataset string) error
	GetCheckRule(ctx context.Context, origin string, dataset string) (string, error)
	UpdateCheckRule(ctx context.Context, origin string, ruleYAML string, dataset string) error
	DeleteCheckRule(ctx context.Context, origin string, dataset string) error
	ResolveCheckRule(ctx context.Context, origin string, dataset string) (string, string, error)

	CreateRecordingRule(ctx context.Context, origin string, ruleJSON string, dataset string) error
	GetRecordingRule(ctx context.Context, origin string, dataset string) (string, error)
	UpdateRecordingRule(ctx context.Context, origin string, ruleJSON string, dataset string) error
	DeleteRecordingRule(ctx context.Context, origin string, dataset string) error
	// ResolveRecordingRule returns the server-assigned id of the recording rule
	// with the given origin (no deep-link URL — the Dash0 web app does not
	// expose a per-recording-rule page).
	ResolveRecordingRule(ctx context.Context, origin string, dataset string) (string, error)

	CreateNotificationChannel(ctx context.Context, origin string, channelJSON string) error
	GetNotificationChannel(ctx context.Context, origin string) (string, error)
	UpdateNotificationChannel(ctx context.Context, origin string, channelJSON string) error
	DeleteNotificationChannel(ctx context.Context, origin string) error
	ResolveNotificationChannel(ctx context.Context, origin string) (string, string, error)

	// Agent0 custom skills are organization-scoped and addressed by origin or
	// id. CreateCustomSkill upserts by origin and returns the server-assigned
	// id. GetCustomSkill returns the definition with server-managed fields
	// stripped; use CustomSkillIdentity to read its id and origin labels.
	CreateCustomSkill(ctx context.Context, origin string, skillJSON string) (string, error)
	GetCustomSkill(ctx context.Context, originOrID string) (string, error)
	UpdateCustomSkill(ctx context.Context, originOrID string, skillJSON string) error
	DeleteCustomSkill(ctx context.Context, originOrID string) error

	// Datasets are organization-scoped and addressed by slug (spec.slug or
	// the dash0.com/id label, immutable). origin is stamped on
	// dash0.com/origin when non-empty. CreateDataset uses POST (a same-slug
	// create inside the grace period restores a soft-deleted dataset) and
	// returns the slug, which the server derives from the name when unset;
	// UpdateDataset uses PUT by slug. GetDataset returns the definition with
	// server-managed fields stripped.
	CreateDataset(ctx context.Context, origin string, datasetJSON string) (string, error)
	GetDataset(ctx context.Context, slug string) (string, error)
	UpdateDataset(ctx context.Context, slug string, origin string, datasetJSON string) error
	DeleteDataset(ctx context.Context, slug string) error

	// Auth tokens are organization-scoped and addressed by id (UUID) or origin.
	// CreateAuthToken upserts by origin and returns the server-generated id and
	// secret. The API returns the secret only on create, so GetAuthToken returns
	// the definition JSON without it and an empty secret. The secret cannot change
	// through UpdateAuthToken.
	CreateAuthToken(ctx context.Context, origin string, authTokenJSON string) (id string, token string, err error)
	GetAuthToken(ctx context.Context, idOrOrigin string) (definitionJSON string, token string, err error)
	UpdateAuthToken(ctx context.Context, idOrOrigin string, origin string, authTokenJSON string) error
	DeleteAuthToken(ctx context.Context, idOrOrigin string) error

	CreateTeam(ctx context.Context, origin string, teamJSON string) error
	GetTeam(ctx context.Context, origin string) (string, error)
	UpdateTeam(ctx context.Context, origin string, teamJSON string) error
	DeleteTeam(ctx context.Context, origin string) error
	// ResolveTeam returns the server-assigned id of the team with the given
	// origin (no deep-link URL — the Dash0 web app does not currently expose
	// a per-team page distinct from the settings screen).
	ResolveTeam(ctx context.Context, origin string) (string, error)
	// ListTeams returns every team in the organization as typed list items,
	// for data sources that match on fields rather than pass a body through.
	ListTeams(ctx context.Context) ([]*dash0.TeamsListItem, error)

	CreateSpamFilter(ctx context.Context, origin string, filterJSON string, dataset string) error
	GetSpamFilter(ctx context.Context, origin string, dataset string) (string, error)
	UpdateSpamFilter(ctx context.Context, origin string, filterJSON string, dataset string) error
	DeleteSpamFilter(ctx context.Context, origin string, dataset string) error
	// ResolveSpamFilter returns the server-assigned id of the spam filter with
	// the given origin (no deep-link URL — the Dash0 web app does not expose
	// a per-spam-filter page).
	ResolveSpamFilter(ctx context.Context, origin string, dataset string) (string, error)

	// AWS metric scrape configs are addressed by AWS integration id; there is
	// one per integration. GetAwsMetricScrapeConfig returns the definition
	// JSON without labels and annotations, plus the dash0.com/origin label.
	GetAwsMetricScrapeConfig(ctx context.Context, integrationID string) (definitionJSON string, origin string, err error)
	UpdateAwsMetricScrapeConfig(ctx context.Context, integrationID string, origin string, cfgJSON string) error
	DeleteAwsMetricScrapeConfig(ctx context.Context, integrationID string) error

	// AWS log-group policies are addressed by AWS integration id; there is at
	// most one per integration. GetAwsLogGroupPolicy returns the definition
	// JSON without labels and annotations, the dash0.com/origin label, and
	// whether the policy is a deletion tombstone.
	GetAwsLogGroupPolicy(ctx context.Context, integrationID string) (definitionJSON string, origin string, deleted bool, err error)
	UpdateAwsLogGroupPolicy(ctx context.Context, integrationID string, origin string, policyJSON string) error
	DeleteAwsLogGroupPolicy(ctx context.Context, integrationID string, disposition string) error

	CreateTimeSeriesAggregation(ctx context.Context, origin string, tsaJSON string, dataset string) error
	GetTimeSeriesAggregation(ctx context.Context, origin string, dataset string) (string, error)
	UpdateTimeSeriesAggregation(ctx context.Context, origin string, tsaJSON string, dataset string) error
	DeleteTimeSeriesAggregation(ctx context.Context, origin string, dataset string) error
	// ResolveTimeSeriesAggregation returns the server-assigned id of the time
	// series aggregation with the given origin (no deep-link URL — the Dash0
	// web app does not expose a per-aggregation page).
	ResolveTimeSeriesAggregation(ctx context.Context, origin string, dataset string) (string, error)

	CreateSamplingRule(ctx context.Context, origin string, ruleJSON string, dataset string) error
	GetSamplingRule(ctx context.Context, origin string, dataset string) (string, error)
	UpdateSamplingRule(ctx context.Context, origin string, ruleJSON string, dataset string) error
	DeleteSamplingRule(ctx context.Context, origin string, dataset string) error
	// ResolveSamplingRule returns the server-assigned id of the sampling rule
	// with the given origin (no deep-link URL — the Dash0 web app does not
	// expose a per-rule page).
	ResolveSamplingRule(ctx context.Context, origin string, dataset string) (string, error)
	CreateSignalToMetrics(ctx context.Context, origin string, ruleJSON string, dataset string) error
	GetSignalToMetrics(ctx context.Context, origin string, dataset string) (string, error)
	UpdateSignalToMetrics(ctx context.Context, origin string, ruleJSON string, dataset string) error
	DeleteSignalToMetrics(ctx context.Context, origin string, dataset string) error
	// ResolveSignalToMetrics returns the server-assigned id of the
	// signal-to-metrics rule with the given origin (no deep-link URL — the
	// Dash0 web app does not expose a per-rule page).
	ResolveSignalToMetrics(ctx context.Context, origin string, dataset string) (string, error)

	CreateEval(ctx context.Context, origin string, evaluationJSON string, dataset string) error
	GetEval(ctx context.Context, origin string, dataset string) (string, error)
	UpdateEval(ctx context.Context, origin string, evaluationJSON string, dataset string) error
	DeleteEval(ctx context.Context, origin string, dataset string) error
	// ResolveEval returns the server-assigned id of the
	// generative AI evaluation with the given origin (no deep-link URL — the
	// Dash0 web app does not expose a per-evaluation page by id).
	ResolveEval(ctx context.Context, origin string, dataset string) (string, error)
	CreateTelemetryTransformationRule(ctx context.Context, origin string, ruleJSON string, dataset string) (string, error)
	GetTelemetryTransformationRule(ctx context.Context, originOrID string, dataset string) (string, error)
	UpdateTelemetryTransformationRule(ctx context.Context, originOrID string, ruleJSON string, dataset string) error
	DeleteTelemetryTransformationRule(ctx context.Context, originOrID string, dataset string) error

	// SendLogEvent emits a single log record to the Dash0 OTLP/HTTP ingress
	// endpoint. Unlike every other method on this interface it does not manage
	// an asset: log events are point-in-time telemetry with no identity, no
	// desired state, and nothing to read back or delete. It backs the
	// dash0_log_event and dash0_deployment_event actions.
	SendLogEvent(ctx context.Context, event LogEvent, dataset string) error

	CreateSLO(ctx context.Context, origin string, sloJSON string, dataset string) error
	GetSLO(ctx context.Context, origin string, dataset string) (string, error)
	UpdateSLO(ctx context.Context, origin string, sloJSON string, dataset string) error
	DeleteSLO(ctx context.Context, origin string, dataset string) error
	ResolveSLO(ctx context.Context, origin string, dataset string) (string, string, error)
}

// Ensure dash0Client implements Client
var _ Client = &dash0Client{}

// matchOriginID returns the server-assigned internal id of the list item whose
// origin (or, as a fallback, whose id) matches the given identifier, or an
// empty string when no item matches.
//
// The Dash0 web app addresses assets by their internal id, which the
// single-asset endpoints do not return (they only echo the identifier that was
// used to fetch them). The id is therefore resolved from the list endpoint. The
// resolver tries origin first, then falls back to matching the identifier
// against the list item's id — this covers assets originally created in the
// Dash0 UI, which carry no `dash0.com/origin` label. The API's GET/PUT
// endpoints accept either an origin or an id as the identifier, so both
// matching paths produce a consistent result: an origin-matched item's id is
// what the deep-link builder needs, and an id-matched item is already indexed
// by the value the caller passed in.
//
// The accessor extracts the (id, origin) pair from each list item type.
func matchOriginID[T any](items []*T, identifier string, accessor func(*T) (string, *string)) string {
	for _, item := range items {
		if item == nil {
			continue
		}
		id, itemOrigin := accessor(item)
		if itemOrigin != nil && *itemOrigin == identifier {
			return id
		}
		if id != "" && id == identifier {
			return id
		}
	}
	return ""
}

// logResolvedURL emits a debug log for a resolved deep link, mirroring the
// logging done by the per-asset URL resolvers.
func logResolvedURL(ctx context.Context, assetType, origin, resolvedURL string) {
	tflog.Debug(ctx, fmt.Sprintf("Resolved %s URL for origin %s: %s", assetType, origin, resolvedURL))
}

// marshalToJSON marshals a value to a JSON string.
func marshalToJSON(v interface{}) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// unmarshalDashboard parses a JSON string into a DashboardDefinition.
func unmarshalDashboard(jsonStr string) (*dash0.DashboardDefinition, error) {
	var def dash0.DashboardDefinition
	if err := json.Unmarshal([]byte(jsonStr), &def); err != nil {
		return nil, err
	}
	return &def, nil
}

// unmarshalSyntheticCheck parses a JSON string into a SyntheticCheckDefinition.
func unmarshalSyntheticCheck(jsonStr string) (*dash0.SyntheticCheckDefinition, error) {
	var def dash0.SyntheticCheckDefinition
	if err := json.Unmarshal([]byte(jsonStr), &def); err != nil {
		return nil, err
	}
	return &def, nil
}

// unmarshalView parses a JSON string into a ViewDefinition.
func unmarshalView(jsonStr string) (*dash0.ViewDefinition, error) {
	var def dash0.ViewDefinition
	if err := json.Unmarshal([]byte(jsonStr), &def); err != nil {
		return nil, err
	}
	return &def, nil
}

// unmarshalSLO parses a JSON string into a SloDefinition.
func unmarshalSLO(jsonStr string) (*dash0.SloDefinition, error) {
	var def dash0.SloDefinition
	if err := json.Unmarshal([]byte(jsonStr), &def); err != nil {
		return nil, err
	}
	return &def, nil
}
