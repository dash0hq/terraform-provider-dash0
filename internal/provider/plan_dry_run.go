package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	dash0 "github.com/dash0hq/dash0-api-client-go"
	"github.com/dash0hq/terraform-provider-dash0/internal/provider/client"
)

// planDryRun has Dash0 check the write that a plan proposes, without storing anything, when the
// provider's plan_dry_run is enabled.
// It runs the resource's own Create, Update or Delete under dash0.WithDryRun, so the request is the
// one apply would send, and reports what Dash0 rejects as a plan error.
// A write without a server-side dry run fails in the client before it is sent, and is skipped.
func planDryRun(ctx context.Context, enabled bool, c client.Client, defaultDataset string, r resource.Resource, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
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
	case requiresReplace(ctx, req, resp):
		action = "replacement"
		createResp := resource.CreateResponse{State: emptyState(req.Plan)}
		r.Create(dryRunCtx, resource.CreateRequest{Config: req.Config, Plan: resp.Plan, ProviderMeta: req.ProviderMeta}, &createResp)
		diags = createResp.Diagnostics
	default:
		action = "update"
		updateResp := resource.UpdateResponse{State: emptyState(req.Plan)}
		r.Update(dryRunCtx, resource.UpdateRequest{Config: req.Config, Plan: resp.Plan, State: req.State, ProviderMeta: req.ProviderMeta, Private: req.Private}, &updateResp)
		diags = updateResp.Diagnostics
	}

	if !diags.HasError() {
		return
	}
	for _, d := range diags.Errors() {
		if strings.Contains(d.Detail(), dash0.ErrDryRunNotSupported.Error()) {
			resp.Diagnostics.AddWarning("Not checked by Dash0", fmt.Sprintf("The planned %s was validated locally only: Dash0 has no dry run for it yet.", action))
			return
		}
	}
	if dataset := missingDataset(ctx, c, defaultDataset, resp.Plan); dataset != "" {
		resp.Diagnostics.AddWarning("Not checked by Dash0", fmt.Sprintf("The planned %s was validated locally only: Dash0 can check it once dataset %q exists.", action, dataset))
		return
	}
	for _, d := range diags.Errors() {
		resp.Diagnostics.AddError("Dash0 rejected the planned "+action, d.Detail())
	}
}

// missingDataset returns the dataset the planned resource goes to when Dash0 does not have it, as
// when the same plan creates it, and "" otherwise. A resource that leaves dataset unset goes to
// defaultDataset, the provider's.
func missingDataset(ctx context.Context, c client.Client, defaultDataset string, plan tfsdk.Plan) string {
	if c == nil || plan.Raw.IsNull() {
		return ""
	}
	var planned types.String
	if plan.GetAttribute(ctx, path.Root("dataset"), &planned).HasError() {
		return ""
	}
	dataset := defaultDataset
	if !planned.IsNull() && !planned.IsUnknown() && planned.ValueString() != "" {
		dataset = planned.ValueString()
	}
	if dataset == "" {
		return ""
	}
	if _, err := c.GetDataset(ctx, dataset); dash0.IsNotFound(err) {
		return dataset
	}
	return ""
}

// requiresReplace reports whether the plan replaces the resource. The framework adds the paths that
// attribute plan modifiers mark for replacement only after the resource's ModifyPlan, so it runs the
// string attributes' modifiers itself.
func requiresReplace(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) bool {
	if len(resp.RequiresReplace) > 0 {
		return true
	}
	s, ok := resp.Plan.Schema.(schema.Schema)
	if !ok {
		return false
	}
	for name, attr := range s.Attributes {
		stringAttr, ok := attr.(schema.StringAttribute)
		if !ok || len(stringAttr.PlanModifiers) == 0 {
			continue
		}
		attrPath := path.Root(name)
		var configValue, planValue, stateValue types.String
		if req.Config.GetAttribute(ctx, attrPath, &configValue).HasError() ||
			resp.Plan.GetAttribute(ctx, attrPath, &planValue).HasError() ||
			req.State.GetAttribute(ctx, attrPath, &stateValue).HasError() {
			continue
		}
		modifierReq := planmodifier.StringRequest{
			Path:        attrPath,
			Config:      req.Config,
			ConfigValue: configValue,
			Plan:        resp.Plan,
			PlanValue:   planValue,
			State:       req.State,
			StateValue:  stateValue,
		}
		for _, modifier := range stringAttr.PlanModifiers {
			modifierResp := planmodifier.StringResponse{PlanValue: planValue}
			modifier.PlanModifyString(ctx, modifierReq, &modifierResp)
			if modifierResp.RequiresReplace {
				return true
			}
		}
	}
	return false
}

func emptyState(plan tfsdk.Plan) tfsdk.State {
	return tfsdk.State{Schema: plan.Schema, Raw: tftypes.NewValue(plan.Raw.Type(), nil)}
}
