package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// apiUnions names the attributes expanded from a discriminated oneOf by tools/expand-oneof.js: an
// object (or, for a list, each of its elements) with one optional block per variant, the block name
// being the snake_case discriminator value, to the name of the discriminator property. A variant added
// to the API needs no code here. Keep it in sync with UNION_ATTRIBUTES in
// tools/patch-provider-code-spec.js.
var apiUnions = map[string]string{
	"configuration": "type", "aggregate": "type", "functions": "type", "normalizer": "type",
	"processors": "type", "params": "subtype",
	"visualization": "type", "events_overlay": "type", "organize_by": "type", "jit_config": "type",
	"config": "type", "links": "type", "connection_params": "type", "auth": "type",
	"setting": "type", "schedule": "type", "steps": "type", "variables": "type",
}

// apiNames maps the attributes whose API name is not the camelCase of their Terraform name.
var apiNames = map[string]string{"renotify": "renotifyConfig", "identity_provider": "provider"}

func apiName(name string) string {
	if n, ok := apiNames[name]; ok {
		return n
	}
	return camelCase(name)
}

// apiNumberStrings names the attributes the API types as a number or a keyword (`precision`: a
// number of decimals or `max`), which the schema carries as a string.
var apiNumberStrings = map[string]bool{"precision": true}

func camelCase(name string) string {
	parts := strings.Split(name, "_")
	for i := 1; i < len(parts); i++ {
		parts[i] = strings.ToUpper(parts[i][:1]) + parts[i][1:]
	}
	return strings.Join(parts, "")
}

// expandAPIValue converts a Terraform value to its API JSON form: attribute names become
// camelCase, null and unknown values are left out (ok is false), and the blocks of a union
// (see apiUnions) become one object carrying the block's kebab-case name as its discriminator, the
// property named by union.
func expandAPIValue(ctx context.Context, v attr.Value, union string) (value any, ok bool, diags diag.Diagnostics) {
	if v.IsNull() || v.IsUnknown() {
		return nil, false, diags
	}

	switch t := v.(type) {
	case basetypes.StringValuable:
		s, d := t.ToStringValue(ctx)
		return s.ValueString(), true, append(diags, d...)
	case basetypes.Int64Valuable:
		n, d := t.ToInt64Value(ctx)
		return n.ValueInt64(), true, append(diags, d...)
	case basetypes.Float64Valuable:
		n, d := t.ToFloat64Value(ctx)
		return n.ValueFloat64(), true, append(diags, d...)
	case basetypes.BoolValuable:
		b, d := t.ToBoolValue(ctx)
		return b.ValueBool(), true, append(diags, d...)
	case basetypes.ListValuable:
		l, d := t.ToListValue(ctx)
		diags.Append(d...)
		return expandAPIElements(ctx, l.Elements(), union, diags)
	case basetypes.SetValuable:
		s, d := t.ToSetValue(ctx)
		diags.Append(d...)
		return expandAPIElements(ctx, s.Elements(), union, diags)
	case basetypes.MapValuable:
		m, d := t.ToMapValue(ctx)
		diags.Append(d...)
		result := map[string]any{}
		for key, element := range m.Elements() {
			value, ok, d := expandAPIValue(ctx, element, union)
			diags.Append(d...)
			if ok {
				result[key] = value
			}
		}
		return result, true, diags
	case basetypes.ObjectValuable:
		obj, d := t.ToObjectValue(ctx)
		diags.Append(d...)
		attrs := obj.Attributes()
		result := map[string]any{}

		if union != "" && onlyObjects(attrs) {
			selected := ""
			for name, a := range attrs {
				if a.IsNull() || a.IsUnknown() {
					continue
				}
				if selected != "" {
					diags.AddError("Invalid configuration", fmt.Sprintf("Only one of %s and %s can be set", selected, name))
					return nil, false, diags
				}
				selected = name
			}
			if selected == "" {
				diags.AddError("Invalid configuration", "No type set")
				return nil, false, diags
			}
			variant, _, d := expandAPIValue(ctx, attrs[selected], "")
			diags.Append(d...)
			if diags.HasError() {
				return nil, false, diags
			}
			result, _ = variant.(map[string]any)
			if result == nil {
				result = map[string]any{}
			}
			result[union] = strings.ReplaceAll(selected, "_", "-")
			return result, true, diags
		}

		for name, a := range attrs {
			child, ok, d := expandAPIValue(ctx, a, apiUnions[name])
			diags.Append(d...)
			if name == "variables" {
				expandSecretVariables(child)
			}
			if text, isText := child.(string); isText && apiNumberStrings[name] {
				if number, err := strconv.ParseFloat(text, 64); err == nil {
					child = number
				}
			}
			if ok {
				result[apiName(name)] = child
			}
		}
		return result, true, diags
	}

	diags.AddError("Unsupported value", fmt.Sprintf("Cannot convert %T to an API value", v))
	return nil, false, diags
}

// A `secret` block becomes a local API variable with isSecret (see tools/expand-oneof.js).
func expandSecretVariables(variables any) {
	items, _ := variables.([]any)
	for _, item := range items {
		variable, _ := item.(map[string]any)
		switch variable["type"] {
		case "local":
			variable["isSecret"] = false
		case "secret":
			variable["type"] = "local"
			variable["isSecret"] = true
		}
	}
}

// A secret local API variable becomes a `secret` block, whose value is write-only.
func flattenSecretVariables(variables any) {
	items, _ := variables.([]any)
	for _, item := range items {
		variable, _ := item.(map[string]any)
		if variable["type"] == "local" && variable["isSecret"] == true {
			variable["type"] = "secret"
		}
	}
}

// A union has only objects, its variants, which tells it from a plain object of the same name (the
// `params` of a split processor, or of a processor with a single type, hold plain attributes).
func onlyObjects(attrs map[string]attr.Value) bool {
	for _, a := range attrs {
		if _, ok := a.(basetypes.ObjectValuable); !ok {
			return false
		}
	}
	return true
}

func onlyObjectTypes(attrTypes map[string]attr.Type) bool {
	for _, t := range attrTypes {
		if _, ok := t.(basetypes.ObjectTypable); !ok {
			return false
		}
	}
	return true
}

func expandAPIElements(ctx context.Context, elements []attr.Value, union string, diags diag.Diagnostics) (any, bool, diag.Diagnostics) {
	result := make([]any, 0, len(elements))
	for i, element := range elements {
		value, ok, d := expandAPIValue(ctx, element, union)
		diags.Append(d...)
		if !ok {
			diags.AddError("Invalid configuration", fmt.Sprintf("List element %d is null", i))
			continue
		}
		result = append(result, value)
	}
	return result, true, diags
}

func nestedAttributes(a schema.Attribute) map[string]schema.Attribute {
	switch v := a.(type) {
	case schema.SingleNestedAttribute:
		return v.Attributes
	case schema.ListNestedAttribute:
		return v.NestedObject.Attributes
	case schema.SetNestedAttribute:
		return v.NestedObject.Attributes
	case schema.MapNestedAttribute:
		return v.NestedObject.Attributes
	case dsschema.SingleNestedAttribute:
		return resourceAttributes(v.Attributes)
	case dsschema.ListNestedAttribute:
		return resourceAttributes(v.NestedObject.Attributes)
	case dsschema.SetNestedAttribute:
		return resourceAttributes(v.NestedObject.Attributes)
	case dsschema.MapNestedAttribute:
		return resourceAttributes(v.NestedObject.Attributes)
	}
	return nil
}

// resourceAttributes lets flattenAPIValue read the attributes of a data source schema, which share
// the resource attribute interface.
func resourceAttributes(attrs map[string]dsschema.Attribute) map[string]schema.Attribute {
	out := make(map[string]schema.Attribute, len(attrs))
	for name, a := range attrs {
		out[name] = a
	}
	return out
}

func nullOf(ctx context.Context, typ attr.Type) attr.Value {
	v, err := typ.ValueFromTerraform(ctx, tftypes.NewValue(typ.TerraformType(ctx), nil))
	if err != nil {
		panic(err)
	}
	return v
}

// isKnownEmpty reports whether v is a known, empty string, list or map.
func isKnownEmpty(ctx context.Context, v attr.Value) bool {
	if v == nil || v.IsNull() || v.IsUnknown() {
		return false
	}
	switch t := v.(type) {
	case basetypes.StringValuable:
		s, _ := t.ToStringValue(ctx)
		return s.ValueString() == ""
	case basetypes.ListValuable:
		l, _ := t.ToListValue(ctx)
		return len(l.Elements()) == 0
	case basetypes.MapValuable:
		m, _ := t.ToMapValue(ctx)
		return len(m.Elements()) == 0
	}
	return false
}

func priorAttributes(ctx context.Context, prior attr.Value) map[string]attr.Value {
	if o, ok := prior.(basetypes.ObjectValuable); ok && !prior.IsNull() && !prior.IsUnknown() {
		obj, _ := o.ToObjectValue(ctx)
		return obj.Attributes()
	}
	return nil
}

func priorElements(ctx context.Context, prior attr.Value) []attr.Value {
	if l, ok := prior.(basetypes.ListValuable); ok && !prior.IsNull() && !prior.IsUnknown() {
		list, _ := l.ToListValue(ctx)
		return list.Elements()
	}
	return nil
}

func priorMapElements(ctx context.Context, prior attr.Value) map[string]attr.Value {
	if m, ok := prior.(basetypes.MapValuable); ok && !prior.IsNull() && !prior.IsUnknown() {
		mv, _ := m.ToMapValue(ctx)
		return mv.Elements()
	}
	return nil
}

// warnUnsupportedVariant keeps reads forward-compatible: a union variant added to the API after this
// provider version is reported as a warning instead of failing refresh.
func warnUnsupportedVariant(diags *diag.Diagnostics, field, kind string) {
	diags.AddWarning("Unsupported "+field, fmt.Sprintf("The API returned %q, which this provider version does not support; upgrade the provider to manage it", kind))
}

// flattenAPIValue is the reverse of expandAPIValue. children describes the nested attributes
// of an object (or of the objects of a list). A missing value is null, and so is an empty string or
// list for an attribute that is optional and not computed, as the API omits what is not set, unless
// prior (the plan or state value at the same position, or nil) is a known empty value: then the
// empty value is kept, so that `[]` or `""` in the configuration does not become null.
func flattenAPIValue(ctx context.Context, raw any, typ attr.Type, children map[string]schema.Attribute, union string, emptyAsNull bool, prior attr.Value) (attr.Value, diag.Diagnostics) {
	var diags diag.Diagnostics
	emptyAsNull = emptyAsNull && !isKnownEmpty(ctx, prior)

	if raw == nil {
		return nullOf(ctx, typ), diags
	}
	mismatch := func() (attr.Value, diag.Diagnostics) {
		diags.AddError("Invalid API response", fmt.Sprintf("Cannot read %T as %s", raw, typ))
		return nullOf(ctx, typ), diags
	}

	switch t := typ.(type) {
	case basetypes.StringTypable:
		s, ok := raw.(string)
		if !ok {
			switch raw.(type) {
			case map[string]any, []any:
				// free-form JSON (e.g. a webhook payload template) the schema carries as a string
				b, err := json.Marshal(raw)
				if err != nil {
					return mismatch()
				}
				s = string(b)
			default:
				return mismatch()
			}
		}
		if s == "" && emptyAsNull {
			return nullOf(ctx, typ), diags
		}
		v, d := t.ValueFromString(ctx, types.StringValue(s))
		return v, append(diags, d...)
	case basetypes.Int64Typable:
		n, ok := raw.(float64)
		if !ok {
			return mismatch()
		}
		v, d := t.ValueFromInt64(ctx, types.Int64Value(int64(n)))
		return v, append(diags, d...)
	case basetypes.Float64Typable:
		n, ok := raw.(float64)
		if !ok {
			return mismatch()
		}
		v, d := t.ValueFromFloat64(ctx, types.Float64Value(n))
		return v, append(diags, d...)
	case basetypes.NumberTypable:
		n, ok := raw.(float64)
		if !ok {
			return mismatch()
		}
		v, d := t.ValueFromNumber(ctx, types.NumberValue(big.NewFloat(n)))
		return v, append(diags, d...)
	case basetypes.BoolTypable:
		b, ok := raw.(bool)
		if !ok {
			return mismatch()
		}
		v, d := t.ValueFromBool(ctx, types.BoolValue(b))
		return v, append(diags, d...)
	case basetypes.ListTypable:
		items, ok := raw.([]any)
		if !ok {
			return mismatch()
		}
		if len(items) == 0 && emptyAsNull {
			return nullOf(ctx, typ), diags
		}
		elemType := t.(attr.TypeWithElementType).ElementType()
		elems := make([]attr.Value, 0, len(items))
		priors := priorElements(ctx, prior)
		for i, item := range items {
			var elemPrior attr.Value
			if i < len(priors) {
				elemPrior = priors[i]
			}
			elem, d := flattenAPIValue(ctx, item, elemType, children, union, false, elemPrior)
			diags.Append(d...)
			elems = append(elems, elem)
		}
		list, d := types.ListValue(elemType, elems)
		diags.Append(d...)
		if diags.HasError() {
			return nullOf(ctx, typ), diags
		}
		v, d := t.ValueFromList(ctx, list)
		return v, append(diags, d...)
	case basetypes.SetTypable:
		items, ok := raw.([]any)
		if !ok {
			return mismatch()
		}
		if len(items) == 0 && emptyAsNull {
			return nullOf(ctx, typ), diags
		}
		elemType := t.(attr.TypeWithElementType).ElementType()
		elems := make([]attr.Value, 0, len(items))
		for _, item := range items {
			elem, d := flattenAPIValue(ctx, item, elemType, children, union, false, nil)
			diags.Append(d...)
			elems = append(elems, elem)
		}
		set, d := types.SetValue(elemType, elems)
		diags.Append(d...)
		if diags.HasError() {
			return nullOf(ctx, typ), diags
		}
		v, d := t.ValueFromSet(ctx, set)
		return v, append(diags, d...)
	case basetypes.MapTypable:
		items, ok := raw.(map[string]any)
		if !ok {
			return mismatch()
		}
		if len(items) == 0 && emptyAsNull {
			return nullOf(ctx, typ), diags
		}
		elemType := t.(attr.TypeWithElementType).ElementType()
		elems := make(map[string]attr.Value, len(items))
		priors := priorMapElements(ctx, prior)
		for key, item := range items {
			elem, d := flattenAPIValue(ctx, item, elemType, children, union, false, priors[key])
			diags.Append(d...)
			elems[key] = elem
		}
		m, d := types.MapValue(elemType, elems)
		diags.Append(d...)
		if diags.HasError() {
			return nullOf(ctx, typ), diags
		}
		v, d := t.ValueFromMap(ctx, m)
		return v, append(diags, d...)
	case basetypes.ObjectTypable:
		m, ok := raw.(map[string]any)
		if !ok {
			return mismatch()
		}
		attrTypes := t.(attr.TypeWithAttributeTypes).AttributeTypes()
		priors := priorAttributes(ctx, prior)
		attrs := make(map[string]attr.Value, len(attrTypes))
		for name, attrType := range attrTypes {
			attrs[name] = nullOf(ctx, attrType)
		}

		if union != "" && onlyObjectTypes(attrTypes) {
			kind, _ := m[union].(string)
			name := strings.ReplaceAll(kind, "-", "_")
			variant, known := children[name]
			if !known {
				warnUnsupportedVariant(&diags, union, kind)
				if prior != nil {
					return prior, diags
				}
				return nullOf(ctx, typ), diags
			}
			v, d := flattenAPIValue(ctx, m, attrTypes[name], nestedAttributes(variant), "", false, priors[name])
			diags.Append(d...)
			attrs[name] = v
		} else {
			for name, attrType := range attrTypes {
				child := children[name]
				raw := m[apiName(name)]
				if name == "variables" {
					flattenSecretVariables(raw)
				}
				if number, isNumber := raw.(float64); isNumber && apiNumberStrings[name] {
					raw = strconv.FormatFloat(number, 'f', -1, 64)
				}
				v, d := flattenAPIValue(ctx, raw, attrType, nestedAttributes(child), apiUnions[name], child.IsOptional() && !child.IsComputed(), priors[name])
				diags.Append(d...)
				attrs[name] = v
			}
		}

		obj, d := types.ObjectValue(attrTypes, attrs)
		diags.Append(d...)
		if diags.HasError() {
			return nullOf(ctx, typ), diags
		}
		v, d := t.ValueFromObject(ctx, obj)
		return v, append(diags, d...)
	}

	return mismatch()
}

// expandAPIObject turns a planned resource into the API request body. Computed values the plan leaves
// unknown are left out, and so is the id, which belongs to the URL.
func expandAPIObject(ctx context.Context, plan attr.Value) (map[string]any, diag.Diagnostics) {
	value, _, diags := expandAPIValue(ctx, plan, "")
	if diags.HasError() {
		return nil, diags
	}
	body := value.(map[string]any)
	delete(body, "id")
	return body, diags
}

// decodeAPIData reads the `data` object of an API response.
func decodeAPIData(body io.Reader) (map[string]any, diag.Diagnostics) {
	var diags diag.Diagnostics

	raw, err := io.ReadAll(body)
	if err != nil {
		diags.AddError("Parse Error", fmt.Sprintf("Unable to read response body: %s", err))
		return nil, diags
	}

	var apiResp struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(raw, &apiResp); err != nil {
		diags.AddError("Parse Error", fmt.Sprintf("Unable to parse response: %s", err))
		return nil, diags
	}

	return apiResp.Data, diags
}
