package normalizer

import (
	"fmt"
	"slices"
	"unicode/utf8"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Model represents a normalizer configuration.
type Model struct {
	Type types.String `tfsdk:"type"`
	Unit types.String `tfsdk:"unit"`
}

func Validate(m *Model, pathPrefix string) diag.Diagnostics {
	var diags diag.Diagnostics
	if m == nil {
		return diags
	}

	unitType := m.Type.ValueString()
	switch unitType {
	case "duration", "data", "custom":
		if m.Unit.IsUnknown() {
			return diags
		}
		if m.Unit.IsNull() || m.Unit.ValueString() == "" {
			diags.AddError(
				"Invalid normalizer configuration",
				fmt.Sprintf("%s.normalizer: the %q normalizer requires \"unit\".", pathPrefix, unitType),
			)
			return diags
		}
	default:
		return diags
	}

	unit := m.Unit.ValueString()
	switch unitType {
	case "duration":
		if !slices.Contains(durationUnits, unit) {
			diags.AddError(
				"Invalid normalizer configuration",
				fmt.Sprintf("%s.normalizer: unit %q is not valid for the \"duration\" normalizer; must be one of %v.", pathPrefix, unit, durationUnits),
			)
		}
	case "data":
		if !slices.Contains(dataUnits, unit) {
			diags.AddError(
				"Invalid normalizer configuration",
				fmt.Sprintf("%s.normalizer: unit %q is not valid for the \"data\" normalizer; must be one of %v.", pathPrefix, unit, dataUnits),
			)
		}
	case "custom":
		n := utf8.RuneCountInString(unit)
		if n < customUnitMinLength || n > customUnitMaxLength {
			diags.AddError(
				"Invalid normalizer configuration",
				fmt.Sprintf("%s.normalizer: the \"custom\" normalizer unit must be between %d and %d characters, got %d.", pathPrefix, customUnitMinLength, customUnitMaxLength, n),
			)
		}
	}
	return diags
}
