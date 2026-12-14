package provider

import (
	"context"
	"fmt"
	"io"
	"net/http"

	"terraform-provider-tsuga/internal/resource_sensitive_data_scanner_rule"
	"terraform-provider-tsuga/internal/schematype"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = (*sensitiveDataScannerRuleResource)(nil)
	_ resource.ResourceWithConfigure   = (*sensitiveDataScannerRuleResource)(nil)
	_ resource.ResourceWithImportState = (*sensitiveDataScannerRuleResource)(nil)
)

// Mirrors the backend seed defaults (synchronizeDefaultSdsRules and the spans column defaults),
// which every rule shares.
var sensitiveDataScannerRuleDefaults = map[string]any{
	"logs":  map[string]any{"isEnabled": false, "config": map[string]any{"type": "no-action"}},
	"spans": map[string]any{"isEnabled": false, "config": map[string]any{"type": "no-action"}},
}

func NewSensitiveDataScannerRuleResource() resource.Resource {
	return &sensitiveDataScannerRuleResource{}
}

// The rules are a fixed catalog without create or delete endpoints: Create takes over the
// settings of an existing rule and Delete resets them to the defaults.
type sensitiveDataScannerRuleResource struct {
	client *TsugaClient
}

func (r *sensitiveDataScannerRuleResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *sensitiveDataScannerRuleResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_sensitive_data_scanner_rule"
}

func (r *sensitiveDataScannerRuleResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schematype.Cache(resource_sensitive_data_scanner_rule.SensitiveDataScannerRuleResourceSchema(ctx))
}

func (r *sensitiveDataScannerRuleResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("key"), req, resp)
}

func (r *sensitiveDataScannerRuleResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan types.Object
	var key types.String

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("key"), &key)...)
	if resp.Diagnostics.HasError() {
		return
	}

	newState, diags := r.putSettings(ctx, key.ValueString(), plan, "create")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, newState)...)
}

func (r *sensitiveDataScannerRuleResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var key types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("key"), &key)...)
	if resp.Diagnostics.HasError() {
		return
	}

	httpResp, err := r.client.doRequest(ctx, http.MethodGet, sensitiveDataScannerRulePath(key.ValueString()), nil)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read sensitive data scanner rule: %s", err))
		return
	}
	defer func() { _ = httpResp.Body.Close() }()

	if httpResp.StatusCode == http.StatusNotFound {
		resp.State.RemoveResource(ctx)
		return
	}

	if err := r.client.checkResponse(httpResp); err != nil {
		resp.Diagnostics.AddError("API Error", fmt.Sprintf("Unable to read sensitive data scanner rule: %s", err))
		return
	}

	r.readJSON(ctx, httpResp.Body, resp)
}

func (r *sensitiveDataScannerRuleResource) readJSON(ctx context.Context, body io.Reader, resp *resource.ReadResponse) {
	newState, diags := parseSensitiveDataScannerRuleResponse(ctx, body)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, newState)...)
}

func (r *sensitiveDataScannerRuleResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan types.Object
	var key types.String

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("key"), &key)...)
	if resp.Diagnostics.HasError() {
		return
	}

	newState, diags := r.putSettings(ctx, key.ValueString(), plan, "update")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, newState)...)
}

func (r *sensitiveDataScannerRuleResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var key types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("key"), &key)...)
	if resp.Diagnostics.HasError() {
		return
	}

	httpResp, err := r.client.doRequest(ctx, http.MethodPut, sensitiveDataScannerRulePath(key.ValueString()), sensitiveDataScannerRuleDefaults)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to reset sensitive data scanner rule: %s", err))
		return
	}
	defer func() { _ = httpResp.Body.Close() }()

	if httpResp.StatusCode != http.StatusNotFound {
		if err := r.client.checkResponse(httpResp); err != nil {
			resp.Diagnostics.AddError("API Error", fmt.Sprintf("Unable to reset sensitive data scanner rule: %s", err))
			return
		}
	}
}

func (r *sensitiveDataScannerRuleResource) putSettings(ctx context.Context, key string, plan attr.Value, operation string) (attr.Value, diag.Diagnostics) {
	requestBody, diags := expandSensitiveDataScannerRule(ctx, plan)
	if diags.HasError() {
		return nil, diags
	}

	httpResp, err := r.client.doRequest(ctx, http.MethodPut, sensitiveDataScannerRulePath(key), requestBody)
	if err != nil {
		diags.AddError("Client Error", fmt.Sprintf("Unable to %s sensitive data scanner rule: %s", operation, err))
		return nil, diags
	}
	defer func() { _ = httpResp.Body.Close() }()

	if err := r.client.checkResponse(httpResp); err != nil {
		diags.AddError("API Error", fmt.Sprintf("Unable to %s sensitive data scanner rule: %s", operation, err))
		return nil, diags
	}

	return parseSensitiveDataScannerRuleResponse(ctx, httpResp.Body)
}

func sensitiveDataScannerRulePath(key string) string {
	return fmt.Sprintf("/v1/sensitive-data-scanner-rules/%s", key)
}

// The PUT body only carries the settings: the key belongs to the URL and the rest is read-only.
func expandSensitiveDataScannerRule(ctx context.Context, plan attr.Value) (map[string]any, diag.Diagnostics) {
	body, diags := expandAPIObject(ctx, plan)
	if diags.HasError() {
		return nil, diags
	}
	return map[string]any{"logs": body["logs"], "spans": body["spans"]}, diags
}

func parseSensitiveDataScannerRuleResponse(ctx context.Context, body io.Reader) (attr.Value, diag.Diagnostics) {
	data, diags := decodeAPIData(body)
	if diags.HasError() {
		return nil, diags
	}

	s := resource_sensitive_data_scanner_rule.SensitiveDataScannerRuleResourceSchema(ctx)
	state, d := flattenAPIValue(ctx, data, s.Type(), s.Attributes, "", false, nil)
	return state, append(diags, d...)
}
