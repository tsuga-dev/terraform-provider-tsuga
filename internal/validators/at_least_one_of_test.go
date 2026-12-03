package validators

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestAtLeastOneOf(t *testing.T) {
	attrTypes := map[string]attr.Type{"a": types.StringType, "b": types.StringType}
	object := func(a, b types.String) types.Object {
		return types.ObjectValueMust(attrTypes, map[string]attr.Value{"a": a, "b": b})
	}

	tests := map[string]struct {
		value   types.Object
		wantErr bool
	}{
		"omitted":     {value: types.ObjectNull(attrTypes)},
		"unknown":     {value: types.ObjectUnknown(attrTypes)},
		"empty":       {value: object(types.StringNull(), types.StringNull()), wantErr: true},
		"one set":     {value: object(types.StringValue("x"), types.StringNull())},
		"one unknown": {value: object(types.StringUnknown(), types.StringNull())},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			resp := &validator.ObjectResponse{}
			AtLeastOneOf("Invalid filters", "filter").ValidateObject(context.Background(), validator.ObjectRequest{ConfigValue: tc.value}, resp)
			if got := resp.Diagnostics.HasError(); got != tc.wantErr {
				t.Fatalf("HasError() = %v, want %v: %v", got, tc.wantErr, resp.Diagnostics)
			}
		})
	}
}
