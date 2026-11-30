package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"terraform-provider-tsuga/internal/resource_monitor"
	"terraform-provider-tsuga/internal/schematype"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

var (
	_ resource.Resource                   = (*monitorResource)(nil)
	_ resource.ResourceWithConfigure      = (*monitorResource)(nil)
	_ resource.ResourceWithImportState    = (*monitorResource)(nil)
	_ resource.ResourceWithValidateConfig = (*monitorResource)(nil)
)

// anomalyConditionTypePlaceholder is sent to the API when creating/updating anomaly monitors.
// The API computes and returns the actual condition type (rate, error, cpu, general).
const anomalyConditionTypePlaceholder = "to_be_set"

// monitorUnions names the attributes expanded from a discriminated oneOf: an object (or, for a list,
// each of its elements) with one optional block per variant, the block name being the snake_case
// discriminator value. A variant added to the API needs no code here.
var monitorUnions = map[string]bool{"configuration": true, "aggregate": true, "functions": true}

// maxConsecutiveWindowsSpanMinutes mirrors the API's limit of 3 days, which only applies above 1 window.
const maxConsecutiveWindowsSpanMinutes = 3 * 24 * 60

func NewMonitorResource() resource.Resource {
	return &monitorResource{}
}

type monitorResource struct {
	client *TsugaClient
}

func (r *monitorResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*TsugaClient)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *TsugaClient, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}

	r.client = client
}

func (r *monitorResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_monitor"
}

func (r *monitorResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schematype.Cache(resource_monitor.MonitorResourceSchema(ctx))
}

func (r *monitorResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config types.Object
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(validateMonitorObjects(ctx, config, "")...)
}

// validateMonitorObjects checks the cross-field rules the schema cannot express, on every object that
// carries the fields involved (every threshold and anomaly configuration, whatever its type).
func validateMonitorObjects(ctx context.Context, v attr.Value, prefix string) diag.Diagnostics {
	var diags diag.Diagnostics

	switch t := v.(type) {
	case basetypes.ObjectValuable:
		obj, d := t.ToObjectValue(ctx)
		diags.Append(d...)
		attrs := obj.Attributes()

		if logic, ok := knownString(ctx, attrs["aggregation_alert_logic"]); ok && logic == "proportion" {
			if threshold, has := attrs["proportion_alert_threshold"]; has && threshold.IsNull() {
				diags.AddError("Invalid configuration", fmt.Sprintf("%s.proportion_alert_threshold is required when aggregation_alert_logic is 'proportion'", prefix))
			}
		}
		if windows, ok := knownInt(ctx, attrs["consecutive_windows"]); ok && windows > 1 {
			if timeframe, ok := knownInt(ctx, attrs["timeframe"]); ok && timeframe > maxConsecutiveWindowsSpanMinutes/windows {
				diags.AddError(
					"Invalid configuration",
					fmt.Sprintf("%s.consecutive_windows × %s.timeframe must not exceed %d minutes (3 days) when consecutive_windows is above 1, got %d × %d minutes", prefix, prefix, maxConsecutiveWindowsSpanMinutes, windows, timeframe),
				)
			}
		}

		for name, child := range attrs {
			childPrefix := name
			if prefix != "" {
				childPrefix = prefix + "." + name
			}
			diags.Append(validateMonitorObjects(ctx, child, childPrefix)...)
		}
	case basetypes.ListValuable:
		list, d := t.ToListValue(ctx)
		diags.Append(d...)
		for i, elem := range list.Elements() {
			diags.Append(validateMonitorObjects(ctx, elem, fmt.Sprintf("%s[%d]", prefix, i))...)
		}
	}

	return diags
}

func knownString(ctx context.Context, v attr.Value) (string, bool) {
	s, ok := v.(basetypes.StringValuable)
	if !ok || v.IsNull() || v.IsUnknown() {
		return "", false
	}
	str, _ := s.ToStringValue(ctx)
	return str.ValueString(), true
}

func knownInt(ctx context.Context, v attr.Value) (int64, bool) {
	i, ok := v.(basetypes.Int64Valuable)
	if !ok || v.IsNull() || v.IsUnknown() {
		return 0, false
	}
	n, _ := i.ToInt64Value(ctx)
	return n.ValueInt64(), true
}

func (r *monitorResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *monitorResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan types.Object

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	requestBody, diags := buildMonitorRequestBody(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	newState, diags := r.createOrUpdateMonitor(ctx, http.MethodPost, "/v1/monitors", requestBody, "create")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, newState)...)
}

func (r *monitorResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	// Read only the id from state: on import the state holds just the id.
	var id types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("id"), &id)...)
	if resp.Diagnostics.HasError() {
		return
	}

	urlPath := fmt.Sprintf("/v1/monitors/%s", id.ValueString())
	httpResp, err := r.client.doRequest(ctx, http.MethodGet, urlPath, nil)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read monitor: %s", err))
		return
	}
	defer func() { _ = httpResp.Body.Close() }()

	if httpResp.StatusCode == http.StatusNotFound {
		resp.State.RemoveResource(ctx)
		return
	}

	if err := r.client.checkResponse(httpResp); err != nil {
		resp.Diagnostics.AddError("API Error", fmt.Sprintf("Unable to read monitor: %s", err))
		return
	}

	r.readJSON(ctx, httpResp.Body, resp)
}

func (r *monitorResource) readJSON(ctx context.Context, body io.Reader, resp *resource.ReadResponse) {
	newState, diags := parseMonitorResponse(ctx, body)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, newState)...)
}

func (r *monitorResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan types.Object
	var id types.String

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("id"), &id)...)
	if resp.Diagnostics.HasError() {
		return
	}

	requestBody, diags := buildMonitorRequestBody(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	urlPath := fmt.Sprintf("/v1/monitors/%s", id.ValueString())
	newState, diags := r.createOrUpdateMonitor(ctx, http.MethodPut, urlPath, requestBody, "update")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, newState)...)
}

func (r *monitorResource) createOrUpdateMonitor(ctx context.Context, method, path string, requestBody map[string]any, operation string) (attr.Value, diag.Diagnostics) {
	var diags diag.Diagnostics

	httpResp, err := r.client.doRequest(ctx, method, path, requestBody)
	if err != nil {
		diags.AddError("Client Error", fmt.Sprintf("Unable to %s monitor: %s", operation, err))
		return nil, diags
	}
	defer func() { _ = httpResp.Body.Close() }()

	if err := r.client.checkResponse(httpResp); err != nil {
		diags.AddError("API Error", fmt.Sprintf("Unable to %s monitor: %s", operation, err))
		return nil, diags
	}

	return parseMonitorResponse(ctx, httpResp.Body)
}

func (r *monitorResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var id types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("id"), &id)...)
	if resp.Diagnostics.HasError() {
		return
	}

	urlPath := fmt.Sprintf("/v1/monitors/%s", id.ValueString())
	httpResp, err := r.client.doRequest(ctx, http.MethodDelete, urlPath, map[string]interface{}{})
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to delete monitor: %s", err))
		return
	}
	defer func() { _ = httpResp.Body.Close() }()

	if httpResp.StatusCode != http.StatusNotFound {
		if err := r.client.checkResponse(httpResp); err != nil {
			resp.Diagnostics.AddError("API Error", fmt.Sprintf("Unable to delete monitor: %s", err))
			return
		}
	}
}

func parseMonitorResponse(ctx context.Context, body io.Reader) (attr.Value, diag.Diagnostics) {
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

	return flattenMonitor(ctx, apiResp.Data)
}

// buildMonitorRequestBody turns the planned monitor into the API request body.
func buildMonitorRequestBody(ctx context.Context, plan attr.Value) (map[string]any, diag.Diagnostics) {
	value, _, diags := expandMonitorValue(ctx, plan, false)
	if diags.HasError() {
		return nil, diags
	}
	body := value.(map[string]any)

	delete(body, "id")
	// Sent even when null so dropping the attribute moves the monitor out of its folder.
	if _, ok := body["folderId"]; !ok {
		body["folderId"] = nil
	}
	if _, ok := body["clusterIds"]; !ok {
		body["clusterIds"] = []string{}
	}
	if configuration, ok := body["configuration"].(map[string]any); ok {
		if condition, ok := configuration["condition"].(map[string]any); ok && condition["conditionType"] == nil {
			condition["conditionType"] = anomalyConditionTypePlaceholder
		}
	}

	return body, diags
}

func camelCase(name string) string {
	parts := strings.Split(name, "_")
	for i := 1; i < len(parts); i++ {
		parts[i] = strings.ToUpper(parts[i][:1]) + parts[i][1:]
	}
	return strings.Join(parts, "")
}

// expandMonitorValue converts a Terraform value to its API JSON form: attribute names become
// camelCase, null and unknown values are left out (ok is false), and the blocks of a union
// (see monitorUnions) become one object carrying the block's kebab-case name as its type.
func expandMonitorValue(ctx context.Context, v attr.Value, union bool) (value any, ok bool, diags diag.Diagnostics) {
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
		return expandMonitorElements(ctx, l.Elements(), union, diags)
	case basetypes.SetValuable:
		s, d := t.ToSetValue(ctx)
		diags.Append(d...)
		return expandMonitorElements(ctx, s.Elements(), union, diags)
	case basetypes.ObjectValuable:
		obj, d := t.ToObjectValue(ctx)
		diags.Append(d...)
		attrs := obj.Attributes()
		result := map[string]any{}

		if union {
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
			variant, _, d := expandMonitorValue(ctx, attrs[selected], false)
			diags.Append(d...)
			if diags.HasError() {
				return nil, false, diags
			}
			result = variant.(map[string]any)
			result["type"] = strings.ReplaceAll(selected, "_", "-")
			return result, true, diags
		}

		for name, a := range attrs {
			child, ok, d := expandMonitorValue(ctx, a, monitorUnions[name])
			diags.Append(d...)
			if ok {
				result[camelCase(name)] = child
			}
		}
		return result, true, diags
	}

	diags.AddError("Unsupported value", fmt.Sprintf("Cannot convert %T to an API value", v))
	return nil, false, diags
}

func expandMonitorElements(ctx context.Context, elements []attr.Value, union bool, diags diag.Diagnostics) (any, bool, diag.Diagnostics) {
	result := make([]any, 0, len(elements))
	for _, element := range elements {
		value, ok, d := expandMonitorValue(ctx, element, union)
		diags.Append(d...)
		if ok {
			result = append(result, value)
		}
	}
	return result, true, diags
}

// flattenMonitor converts the API monitor to a Terraform value of the resource schema's type.
func flattenMonitor(ctx context.Context, data map[string]any) (attr.Value, diag.Diagnostics) {
	s := resource_monitor.MonitorResourceSchema(ctx)
	return flattenMonitorValue(ctx, data, s.Type(), s.Attributes, false, false)
}

func nestedAttributes(a schema.Attribute) map[string]schema.Attribute {
	switch v := a.(type) {
	case schema.SingleNestedAttribute:
		return v.Attributes
	case schema.ListNestedAttribute:
		return v.NestedObject.Attributes
	case schema.SetNestedAttribute:
		return v.NestedObject.Attributes
	}
	return nil
}

func nullOf(ctx context.Context, typ attr.Type) attr.Value {
	v, err := typ.ValueFromTerraform(ctx, tftypes.NewValue(typ.TerraformType(ctx), nil))
	if err != nil {
		panic(err)
	}
	return v
}

// flattenMonitorValue is the reverse of expandMonitorValue. children describes the nested attributes
// of an object (or of the objects of a list). A missing value is null, and so is an empty string or
// list for an attribute that is optional and not computed, as the API omits what is not set.
func flattenMonitorValue(ctx context.Context, raw any, typ attr.Type, children map[string]schema.Attribute, union, emptyAsNull bool) (attr.Value, diag.Diagnostics) {
	var diags diag.Diagnostics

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
			return mismatch()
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
		for _, item := range items {
			elem, d := flattenMonitorValue(ctx, item, elemType, children, union, false)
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
	case basetypes.ObjectTypable:
		m, ok := raw.(map[string]any)
		if !ok {
			return mismatch()
		}
		attrTypes := t.(attr.TypeWithAttributeTypes).AttributeTypes()
		attrs := make(map[string]attr.Value, len(attrTypes))
		for name, attrType := range attrTypes {
			attrs[name] = nullOf(ctx, attrType)
		}

		if union {
			kind, _ := m["type"].(string)
			name := strings.ReplaceAll(kind, "-", "_")
			variant, known := children[name]
			if !known {
				diags.AddError("Unknown type", fmt.Sprintf("The API returned %q, which this provider version does not support", kind))
				return nullOf(ctx, typ), diags
			}
			v, d := flattenMonitorValue(ctx, m, attrTypes[name], nestedAttributes(variant), false, false)
			diags.Append(d...)
			attrs[name] = v
		} else {
			for name, attrType := range attrTypes {
				child := children[name]
				v, d := flattenMonitorValue(ctx, m[camelCase(name)], attrType, nestedAttributes(child), monitorUnions[name], child.IsOptional() && !child.IsComputed())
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
