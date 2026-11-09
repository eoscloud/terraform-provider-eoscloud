package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"go.eoscloud.io/go-eoscloud/eoscloud/compute/model"
)

func stringsToList(_ context.Context, strs []string) (types.List, diag.Diagnostics) {
	if len(strs) == 0 {
		return types.ListValueMust(types.StringType, []attr.Value{}), nil
	}
	elems := make([]attr.Value, len(strs))
	for i, s := range strs {
		elems[i] = types.StringValue(s)
	}
	return types.ListValue(types.StringType, elems)
}

// stringsToListLike converts actual to a list, ordered like the prior list value
// (plan or state) so API-side reordering does not cause inconsistent results.
func stringsToListLike(ctx context.Context, prior types.List, actual []string) (types.List, diag.Diagnostics) {
	p, diags := listToStrings(ctx, prior)
	if diags.HasError() {
		return types.ListNull(types.StringType), diags
	}
	l, d := stringsToList(ctx, orderLike(p, actual))
	diags.Append(d...)
	return l, diags
}

func listToStrings(ctx context.Context, list types.List) ([]string, diag.Diagnostics) {
	if list.IsNull() || list.IsUnknown() {
		return nil, nil
	}
	var strs []string
	diags := list.ElementsAs(ctx, &strs, false)
	return strs, diags
}

func stringsToSet(_ context.Context, strs []string) (types.Set, diag.Diagnostics) {
	elems := make([]attr.Value, len(strs))
	for i, s := range strs {
		elems[i] = types.StringValue(s)
	}
	return types.SetValue(types.StringType, elems)
}

func setToStrings(ctx context.Context, set types.Set) ([]string, diag.Diagnostics) {
	if set.IsNull() || set.IsUnknown() {
		return nil, nil
	}
	var strs []string
	diags := set.ElementsAs(ctx, &strs, false)
	return strs, diags
}

// listToStringsPtr distinguishes an unset list (nil pointer, omitted from the
// request so the API leaves the field untouched) from an explicitly empty one
// (pointer to an empty, non-nil slice, sent as [] so the API clears the field).
func listToStringsPtr(ctx context.Context, list types.List) (*[]string, diag.Diagnostics) {
	if list.IsNull() || list.IsUnknown() {
		return nil, nil
	}
	var strs []string
	diags := list.ElementsAs(ctx, &strs, false)
	if strs == nil {
		strs = []string{}
	}
	return &strs, diags
}

const (
	selectorVMPrefix    = "@"
	selectorGroupPrefix = "+"
)

// stringToACLSelector parses "@<id>", "+<id>" or a plain IP/CIDR.
func stringToACLSelector(s string) model.ACLSelectorValue {
	switch {
	case strings.HasPrefix(s, selectorVMPrefix):
		return model.NewACLSelector(model.NewACLSelectorVM(strings.TrimPrefix(s, selectorVMPrefix)))
	case strings.HasPrefix(s, selectorGroupPrefix):
		return model.NewACLSelector(model.NewACLSelectorGroup(strings.TrimPrefix(s, selectorGroupPrefix)))
	}
	return model.NewACLSelector(model.NewACLSelectorIP(s))
}

func aclSelectorToString(v model.ACLSelectorValue) (string, error) {
	switch s := v.ACLSelector.(type) {
	case model.ACLSelectorIP:
		return s.IP, nil
	case model.ACLSelectorVM:
		return selectorVMPrefix + s.ID, nil
	case model.ACLSelectorGroup:
		return selectorGroupPrefix + s.ID, nil
	case nil:
		return "", fmt.Errorf("empty ACL selector")
	}
	return "", fmt.Errorf("unsupported ACL selector type %q", v.SelectorType())
}

func aclSelectorsToList(ctx context.Context, prior types.List, sels []model.ACLSelectorValue) (types.List, diag.Diagnostics) {
	strs := make([]string, 0, len(sels))
	for _, v := range sels {
		s, err := aclSelectorToString(v)
		if err != nil {
			var diags diag.Diagnostics
			diags.AddError("Unsupported ACL selector", err.Error())
			return types.ListNull(types.StringType), diags
		}
		strs = append(strs, s)
	}
	return stringsToListLike(ctx, prior, strs)
}

func listToACLSelectorsPtr(ctx context.Context, list types.List) (*[]model.ACLSelectorValue, diag.Diagnostics) {
	strs, diags := listToStringsPtr(ctx, list)
	if strs == nil {
		return nil, diags
	}
	sels := make([]model.ACLSelectorValue, len(*strs))
	for i, s := range *strs {
		sels[i] = stringToACLSelector(s)
	}
	return &sels, diags
}

// stringToPortForwardTarget parses "@<id>" or a plain IP.
func stringToPortForwardTarget(s string) *model.PortForwardTargetValue {
	if strings.HasPrefix(s, selectorVMPrefix) {
		return model.NewPortForwardTarget(model.NewPortForwardTargetVM(strings.TrimPrefix(s, selectorVMPrefix)))
	}
	return model.NewPortForwardTarget(model.NewPortForwardTargetIP(s))
}

func portForwardTargetToString(v *model.PortForwardTargetValue) (string, error) {
	if v == nil {
		return "", nil
	}
	switch t := v.PortForwardTarget.(type) {
	case model.PortForwardTargetIP:
		return t.IP, nil
	case model.PortForwardTargetVM:
		return selectorVMPrefix + t.ID, nil
	case nil:
		return "", nil
	}
	return "", fmt.Errorf("unsupported port forward target type %q", v.TargetType())
}
