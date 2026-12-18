package provider

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	dash0 "github.com/dash0hq/dash0-api-client-go"
	"github.com/dash0hq/terraform-provider-dash0/internal/provider/client"
)

type fakeWriteResource struct {
	err     error
	calls   []string
	dryRuns []bool
}

func (f *fakeWriteResource) Metadata(context.Context, resource.MetadataRequest, *resource.MetadataResponse) {
}

func (f *fakeWriteResource) Schema(context.Context, resource.SchemaRequest, *resource.SchemaResponse) {
}

func (f *fakeWriteResource) record(ctx context.Context, call string) error {
	f.calls = append(f.calls, call)
	f.dryRuns = append(f.dryRuns, dash0.IsDryRun(ctx))
	return f.err
}

func (f *fakeWriteResource) Create(ctx context.Context, _ resource.CreateRequest, resp *resource.CreateResponse) {
	if err := f.record(ctx, "create"); err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to create, got error: %s", err))
	}
}

func (f *fakeWriteResource) Read(context.Context, resource.ReadRequest, *resource.ReadResponse) {}

func (f *fakeWriteResource) Update(ctx context.Context, _ resource.UpdateRequest, resp *resource.UpdateResponse) {
	if err := f.record(ctx, "update"); err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to update, got error: %s", err))
	}
}

func (f *fakeWriteResource) Delete(ctx context.Context, _ resource.DeleteRequest, resp *resource.DeleteResponse) {
	if err := f.record(ctx, "delete"); err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to delete, got error: %s", err))
	}
}

var fakeWriteSchema = schema.Schema{Attributes: map[string]schema.Attribute{
	"yaml":    schema.StringAttribute{Optional: true},
	"dataset": schema.StringAttribute{Optional: true, PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}},
}}

var fakeWriteType = tftypes.Object{AttributeTypes: map[string]tftypes.Type{"yaml": tftypes.String, "dataset": tftypes.String}}

func fakeWriteValue(v interface{}) tftypes.Value {
	return fakeWriteValueIn(v, "default")
}

func fakeWriteValueIn(v interface{}, dataset string) tftypes.Value {
	if v == nil {
		return tftypes.NewValue(fakeWriteType, nil)
	}
	return tftypes.NewValue(fakeWriteType, map[string]tftypes.Value{
		"yaml":    tftypes.NewValue(tftypes.String, v),
		"dataset": tftypes.NewValue(tftypes.String, dataset),
	})
}

func fakeModifyPlan(config, state, plan tftypes.Value) (resource.ModifyPlanRequest, *resource.ModifyPlanResponse) {
	req := resource.ModifyPlanRequest{
		Config: tfsdk.Config{Schema: fakeWriteSchema, Raw: config},
		State:  tfsdk.State{Schema: fakeWriteSchema, Raw: state},
		Plan:   tfsdk.Plan{Schema: fakeWriteSchema, Raw: plan},
	}
	return req, &resource.ModifyPlanResponse{Plan: req.Plan}
}

func TestPlanDryRun(t *testing.T) {
	a, b := fakeWriteValue("a: 1"), fakeWriteValue("a: 2")
	none := fakeWriteValue(nil)
	unknown := fakeWriteValue(tftypes.UnknownValue)
	elsewhere := fakeWriteValueIn("a: 1", "other")

	tests := []struct {
		name                string
		enabled             bool
		config, state, plan tftypes.Value
		err                 error
		replaceRequested    bool
		earlierError        bool
		wantCalls           []string
		wantErrorSummary    string
		wantWarningSummary  string
	}{
		{name: "disabled", config: a, state: none, plan: a},
		{name: "create", enabled: true, config: a, state: none, plan: a, wantCalls: []string{"create"}},
		{name: "update", enabled: true, config: b, state: a, plan: b, wantCalls: []string{"update"}},
		{name: "delete", enabled: true, config: none, state: a, plan: none, wantCalls: []string{"delete"}},
		{name: "no change", enabled: true, config: a, state: a, plan: a},
		{name: "replacement by an attribute", enabled: true, config: elsewhere, state: a, plan: elsewhere, wantCalls: []string{"create"}},
		{name: "replacement requested by the resource", enabled: true, config: b, state: a, plan: b, replaceRequested: true, wantCalls: []string{"create"}},
		{name: "rejected replacement", enabled: true, config: elsewhere, state: a, plan: elsewhere, err: fmt.Errorf("dash0 api error: invalid (status: 400)"),
			wantCalls: []string{"create"}, wantErrorSummary: "Dash0 rejected the planned replacement"},
		{name: "earlier error", enabled: true, config: a, state: none, plan: a, earlierError: true, wantErrorSummary: "earlier"},
		{name: "values known after apply", enabled: true, config: unknown, state: none, plan: unknown},
		{name: "rejected", enabled: true, config: a, state: none, plan: a, err: fmt.Errorf("dash0 api error: invalid (status: 400)"),
			wantCalls: []string{"create"}, wantErrorSummary: "Dash0 rejected the planned create"},
		{name: "no server dry run", enabled: true, config: a, state: none, plan: a, err: fmt.Errorf("%w: POST /api/datasets", dash0.ErrDryRunNotSupported),
			wantCalls: []string{"create"}, wantWarningSummary: "Not checked by Dash0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &fakeWriteResource{err: tt.err}
			req, resp := fakeModifyPlan(tt.config, tt.state, tt.plan)
			if tt.replaceRequested {
				resp.RequiresReplace = path.Paths{path.Root("yaml")}
			}
			if tt.earlierError {
				resp.Diagnostics.AddError("earlier", "an earlier plan step failed")
			}

			planDryRun(context.Background(), tt.enabled, nil, "", r, req, resp)

			assert.Equal(t, tt.wantCalls, r.calls)
			for _, dryRun := range r.dryRuns {
				assert.True(t, dryRun, "every write must run under dash0.WithDryRun")
			}
			if tt.wantWarningSummary != "" {
				require.Equal(t, 1, resp.Diagnostics.WarningsCount())
				assert.Equal(t, tt.wantWarningSummary, resp.Diagnostics.Warnings()[0].Summary())
			}
			if tt.wantErrorSummary == "" {
				require.False(t, resp.Diagnostics.HasError(), "diagnostics: %v", resp.Diagnostics)
				return
			}
			require.True(t, resp.Diagnostics.HasError())
			assert.Equal(t, tt.wantErrorSummary, resp.Diagnostics.Errors()[0].Summary())
		})
	}
}

func TestDatasetResource_ModifyPlan_PlanDryRun(t *testing.T) {
	retention60d := strings.Replace(datasetTestYaml, "traces: 30d", "traces: 60d", 1)
	renamed := strings.Replace(datasetTestYaml, "id: production", "id: staging", 1)
	stored := datasetRaw("tf_abc", "production", datasetTestYaml)
	none := tftypes.NewValue(stored.Type(), nil)

	tests := []struct {
		name             string
		state, plan      tftypes.Value
		configYaml       string
		wantDryRunWrites int
	}{
		{name: "create has no server dry run", state: none, plan: datasetRaw(tftypes.UnknownValue, tftypes.UnknownValue, datasetTestYaml), configYaml: datasetTestYaml},
		{name: "slug change replaces, and creation has no server dry run", state: stored, plan: datasetRaw("tf_abc", "production", renamed), configYaml: renamed},
		{name: "update", state: stored, plan: datasetRaw("tf_abc", "production", retention60d), configYaml: retention60d, wantDryRunWrites: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := newMockDash0API()
			server := httptest.NewServer(mock)
			t.Cleanup(server.Close)
			c, err := client.NewDash0Client(server.URL, dash0.StaticAuthTokenProvider("auth_test_token"), false, "test", 3, "")
			require.NoError(t, err)
			r := &DatasetResource{client: c, planDryRun: true}

			s := datasetTestSchema().Schema
			req := resource.ModifyPlanRequest{
				Config: tfsdk.Config{Schema: s, Raw: datasetRaw(nil, nil, tt.configYaml)},
				State:  tfsdk.State{Schema: s, Raw: tt.state},
				Plan:   tfsdk.Plan{Schema: s, Raw: tt.plan},
			}
			resp := &resource.ModifyPlanResponse{Plan: req.Plan}

			r.ModifyPlan(context.Background(), req, resp)

			require.False(t, resp.Diagnostics.HasError(), "diagnostics: %v", resp.Diagnostics)
			var writes int
			for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
				for _, rr := range mock.getRequests(method, "/") {
					assert.Contains(t, rr.Query, "dryRun=true", "planning must send no real write")
					writes++
				}
			}
			assert.Equal(t, tt.wantDryRunWrites, writes)
		})
	}
}
