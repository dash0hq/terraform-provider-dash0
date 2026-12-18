package provider

import (
	"context"
	"fmt"
	"testing"

	dash0 "github.com/dash0hq/dash0-api-client-go"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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

var fakeWriteSchema = schema.Schema{Attributes: map[string]schema.Attribute{"yaml": schema.StringAttribute{Optional: true}}}

func fakeWriteValue(v interface{}) tftypes.Value {
	typ := tftypes.Object{AttributeTypes: map[string]tftypes.Type{"yaml": tftypes.String}}
	if v == nil {
		return tftypes.NewValue(typ, nil)
	}
	return tftypes.NewValue(typ, map[string]tftypes.Value{"yaml": tftypes.NewValue(tftypes.String, v)})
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
	unknown := tftypes.NewValue(tftypes.Object{AttributeTypes: map[string]tftypes.Type{"yaml": tftypes.String}},
		map[string]tftypes.Value{"yaml": tftypes.NewValue(tftypes.String, tftypes.UnknownValue)})

	tests := []struct {
		name                string
		enabled             bool
		config, state, plan tftypes.Value
		err                 error
		wantCalls           []string
		wantErrorSummary    string
	}{
		{name: "disabled", config: a, state: none, plan: a},
		{name: "create", enabled: true, config: a, state: none, plan: a, wantCalls: []string{"create"}},
		{name: "update", enabled: true, config: b, state: a, plan: b, wantCalls: []string{"update"}},
		{name: "delete", enabled: true, config: none, state: a, plan: none, wantCalls: []string{"delete"}},
		{name: "no change", enabled: true, config: a, state: a, plan: a},
		{name: "values known after apply", enabled: true, config: unknown, state: none, plan: unknown},
		{name: "rejected", enabled: true, config: a, state: none, plan: a, err: fmt.Errorf("dash0 api error: invalid (status: 400)"),
			wantCalls: []string{"create"}, wantErrorSummary: "Dash0 rejected the planned create"},
		{name: "no server dry run", enabled: true, config: a, state: none, plan: a, err: fmt.Errorf("%w: POST /api/datasets", dash0.ErrDryRunNotSupported),
			wantCalls: []string{"create"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &fakeWriteResource{err: tt.err}
			req, resp := fakeModifyPlan(tt.config, tt.state, tt.plan)

			planDryRun(context.Background(), tt.enabled, r, req, resp)

			assert.Equal(t, tt.wantCalls, r.calls)
			for _, dryRun := range r.dryRuns {
				assert.True(t, dryRun, "every write must run under dash0.WithDryRun")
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
