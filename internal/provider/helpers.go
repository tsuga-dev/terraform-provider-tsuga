package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// stringValueOrNull converts a Go string to types.String.
// Returns types.StringNull() if the string is empty, otherwise types.StringValue().
func stringValueOrNull(v string) types.String {
	if v == "" {
		return types.StringNull()
	}
	return types.StringValue(v)
}

// expandStringList converts a types.List to a []string.
// Returns nil (not an empty slice) if the list is null or unknown.
func expandStringList(ctx context.Context, value types.List) ([]string, diag.Diagnostics) {
	var diags diag.Diagnostics
	if value.IsNull() || value.IsUnknown() {
		return nil, diags
	}

	var result []string
	diags.Append(value.ElementsAs(ctx, &result, false)...)
	return result, diags
}

func flattenStringListOrNull(values []string) (types.List, diag.Diagnostics) {
	if len(values) == 0 {
		return types.ListNull(types.StringType), nil
	}
	return types.ListValueFrom(context.Background(), types.StringType, values)
}

// Returns nil, not an empty slice, when the set is null or unknown.
func expandStringSet(ctx context.Context, value types.Set) ([]string, diag.Diagnostics) {
	var diags diag.Diagnostics
	if value.IsNull() || value.IsUnknown() {
		return nil, diags
	}

	var result []string
	diags.Append(value.ElementsAs(ctx, &result, false)...)
	return result, diags
}

// expandIntList converts a types.List to a []int64.
// Returns nil (not an empty slice) if the list is null or unknown.
func expandIntList(ctx context.Context, value types.List) ([]int64, diag.Diagnostics) {
	var diags diag.Diagnostics
	if value.IsNull() || value.IsUnknown() {
		return nil, diags
	}

	var result []int64
	diags.Append(value.ElementsAs(ctx, &result, false)...)
	return result, diags
}
