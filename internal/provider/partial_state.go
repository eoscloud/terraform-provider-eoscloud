package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// savePartialState records a resource in state right after the API accepted
// its creation, before any step that can still fail (waiting for readiness,
// reading it back). Without it a failed Create leaves the remote object
// untracked and orphaned; with it Terraform keeps the resource in state marked
// as tainted, so the next apply replaces it.
//
// The state is the plan with every unknown value replaced by null (state must
// not hold unknowns), plus the object id. Further attributes known at this
// point, such as create-only credentials, are passed as extra path/value pairs.
func savePartialState(ctx context.Context, plan tfsdk.Plan, state *tfsdk.State, id string, extra ...partialAttr) diag.Diagnostics {
	var diags diag.Diagnostics
	diags.Append(savePartialStateWithoutID(plan, state)...)
	if diags.HasError() {
		return diags
	}
	diags.Append(state.SetAttribute(ctx, path.Root("id"), id)...)
	for _, e := range extra {
		diags.Append(state.SetAttribute(ctx, path.Root(e.name), e.value)...)
	}
	return diags
}

// partialAttr is an additional top-level attribute to persist in partial state.
type partialAttr struct {
	name  string
	value string
}

// savePartialStateWithoutID is savePartialState for resources that have no id
// attribute (attachments): their plan carries only configured values.
func savePartialStateWithoutID(plan tfsdk.Plan, state *tfsdk.State) diag.Diagnostics {
	var diags diag.Diagnostics
	raw, err := tftypes.Transform(plan.Raw, func(_ *tftypes.AttributePath, v tftypes.Value) (tftypes.Value, error) {
		if !v.IsKnown() {
			return tftypes.NewValue(v.Type(), nil), nil
		}
		return v, nil
	})
	if err != nil {
		diags.AddError("Error saving partial state", err.Error())
		return diags
	}
	state.Raw = raw
	return diags
}
