package resource_external_datastore_connection

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

// connectionTypeRequiresReplaceModifier forces replacement only when the database type (which
// connection_params block is set) changes: the API cannot change it, while every other change,
// a new password included, is an in-place update.
type connectionTypeRequiresReplaceModifier struct{}

func (m connectionTypeRequiresReplaceModifier) Description(_ context.Context) string {
	return "Requires replacement if the database type (which connection_params block is set) changes."
}

func (m connectionTypeRequiresReplaceModifier) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m connectionTypeRequiresReplaceModifier) PlanModifyObject(_ context.Context, req planmodifier.ObjectRequest, resp *planmodifier.ObjectResponse) {
	if req.StateValue.IsNull() || req.PlanValue.IsNull() || req.PlanValue.IsUnknown() {
		return
	}
	if activeConnectionType(req.StateValue) != activeConnectionType(req.PlanValue) {
		resp.RequiresReplace = true
	}
}

func activeConnectionType(params basetypes.ObjectValue) string {
	for name, value := range params.Attributes() {
		if _, ok := value.(basetypes.ObjectValuable); ok && !value.IsNull() && !value.IsUnknown() {
			return name
		}
	}
	return ""
}
