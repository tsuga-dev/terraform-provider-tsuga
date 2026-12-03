package provider

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"terraform-provider-tsuga/internal/resource_monitor"
	"terraform-provider-tsuga/internal/schematype"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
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
	data, diags := decodeAPIData(body)
	if diags.HasError() {
		return nil, diags
	}

	state, d := flattenMonitor(ctx, data)
	return state, append(diags, d...)
}

// buildMonitorRequestBody turns the planned monitor into the API request body.
func buildMonitorRequestBody(ctx context.Context, plan attr.Value) (map[string]any, diag.Diagnostics) {
	body, diags := expandAPIObject(ctx, plan)
	if diags.HasError() {
		return nil, diags
	}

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

// flattenMonitor converts the API monitor to a Terraform value of the resource schema's type.
func flattenMonitor(ctx context.Context, data map[string]any) (attr.Value, diag.Diagnostics) {
	s := resource_monitor.MonitorResourceSchema(ctx)
	return flattenAPIValue(ctx, data, s.Type(), s.Attributes, "", false, nil)
}
