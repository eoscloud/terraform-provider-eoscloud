package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
)

// waitGetterResult converts a typical SDK Get result into the triple that
// waitForStatus expects, treating not-found errors and nil responses as "gone".
func waitGetterResult[T any](v *T, err error, status func(*T) string) (string, bool, error) {
	if err != nil {
		if isNotFound(err) {
			return "", false, nil
		}
		return "", false, err
	}
	if v == nil {
		return "", false, nil
	}
	return status(v), true, nil
}

// deleteAndWait calls del and, on success, waits until the resource is gone.
// It treats a not-found error from del as a no-op (already deleted).
func deleteAndWait(
	ctx context.Context,
	id, kind string,
	del func(context.Context, string) error,
	getter func(context.Context, string) (string, bool, error),
) diag.Diagnostics {
	var diags diag.Diagnostics
	if err := del(ctx, id); err != nil {
		if isNotFound(err) {
			return diags
		}
		diags.AddError("Error deleting "+kind, err.Error())
		return diags
	}
	if err := waitForStatus(ctx, id, getter, "deleted"); err != nil {
		diags.AddError("Error waiting for "+kind+" to be deleted", err.Error())
	}
	return diags
}
