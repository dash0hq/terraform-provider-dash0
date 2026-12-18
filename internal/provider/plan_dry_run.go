package provider

import (
	"context"
	"strings"

	dash0 "github.com/dash0hq/dash0-api-client-go"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// planDryRun has Dash0 check the write that a plan proposes, without storing anything, when the
// provider's plan_dry_run is enabled.
// It runs the resource's own Create, Update or Delete under dash0.WithDryRun, so the request is the
// one apply would send, and reports what Dash0 rejects as a plan error.
// A write without a server-side dry run fails in the client before it is sent, and is skipped.
func planDryRun(ctx context.Context, enabled bool, r resource.Resource, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if !enabled || resp.Diagnostics.HasError() {
		return
	}
	dryRunCtx := dash0.WithDryRun(ctx)

	var diags diag.Diagnostics
	var action string
	switch {
	case req.Plan.Raw.IsNull():
		if req.State.Raw.IsNull() {
			return
		}
		action = "delete"
		deleteResp := resource.DeleteResponse{State: req.State}
		r.Delete(dryRunCtx, resource.DeleteRequest{State: req.State, ProviderMeta: req.ProviderMeta, Private: req.Private}, &deleteResp)
		diags = deleteResp.Diagnostics
	case !req.Config.Raw.IsFullyKnown():
		tflog.Debug(ctx, "Skipping the plan dry run: the configuration has values known only after apply")
		return
	case req.State.Raw.IsNull():
		action = "create"
		createResp := resource.CreateResponse{State: emptyState(req.Plan)}
		r.Create(dryRunCtx, resource.CreateRequest{Config: req.Config, Plan: resp.Plan, ProviderMeta: req.ProviderMeta}, &createResp)
		diags = createResp.Diagnostics
	case resp.Plan.Raw.Equal(req.State.Raw):
		return
	default:
		action = "update"
		updateResp := resource.UpdateResponse{State: emptyState(req.Plan)}
		r.Update(dryRunCtx, resource.UpdateRequest{Config: req.Config, Plan: resp.Plan, State: req.State, ProviderMeta: req.ProviderMeta, Private: req.Private}, &updateResp)
		diags = updateResp.Diagnostics
	}

	for _, d := range diags.Errors() {
		if strings.Contains(d.Detail(), dash0.ErrDryRunNotSupported.Error()) {
			tflog.Debug(ctx, "Skipping the plan dry run: Dash0 has no dry run for this "+action)
			return
		}
	}
	for _, d := range diags.Errors() {
		resp.Diagnostics.AddError("Dash0 rejected the planned "+action, d.Detail())
	}
}

func emptyState(plan tfsdk.Plan) tfsdk.State {
	return tfsdk.State{Schema: plan.Schema, Raw: tftypes.NewValue(plan.Raw.Type(), nil)}
}
