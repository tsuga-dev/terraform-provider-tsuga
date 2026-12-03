package provider

import (
	"context"
	"fmt"
	"io"
	"net/http"

	"terraform-provider-tsuga/internal/resource_metric_route"
	"terraform-provider-tsuga/internal/schematype"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = (*metricRouteResource)(nil)
	_ resource.ResourceWithConfigure   = (*metricRouteResource)(nil)
	_ resource.ResourceWithImportState = (*metricRouteResource)(nil)
)

func NewMetricRouteResource() resource.Resource {
	return &metricRouteResource{}
}

type metricRouteResource struct {
	client *TsugaClient
}

func (r *metricRouteResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *metricRouteResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_metric_route"
}

func (r *metricRouteResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schematype.Cache(resource_metric_route.MetricRouteResourceSchema(ctx))
}

func (r *metricRouteResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *metricRouteResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan types.Object

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	requestBody, diags := expandAPIObject(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	newState, diags := r.createOrUpdateMetricRoute(ctx, http.MethodPost, "/v1/metrics/routes", requestBody, "create")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, newState)...)
}

func (r *metricRouteResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var id types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("id"), &id)...)
	if resp.Diagnostics.HasError() {
		return
	}

	urlPath := fmt.Sprintf("/v1/metrics/routes/%s", id.ValueString())
	httpResp, err := r.client.doRequest(ctx, http.MethodGet, urlPath, nil)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read metric route: %s", err))
		return
	}
	defer func() { _ = httpResp.Body.Close() }()

	if httpResp.StatusCode == http.StatusNotFound {
		resp.State.RemoveResource(ctx)
		return
	}

	if err := r.client.checkResponse(httpResp); err != nil {
		resp.Diagnostics.AddError("API Error", fmt.Sprintf("Unable to read metric route: %s", err))
		return
	}

	r.readJSON(ctx, httpResp.Body, resp)
}

func (r *metricRouteResource) readJSON(ctx context.Context, body io.Reader, resp *resource.ReadResponse) {
	newState, diags := parseMetricRouteResponse(ctx, body)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, newState)...)
}

func (r *metricRouteResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan types.Object
	var id types.String

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("id"), &id)...)
	if resp.Diagnostics.HasError() {
		return
	}

	requestBody, diags := expandAPIObject(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	urlPath := fmt.Sprintf("/v1/metrics/routes/%s", id.ValueString())
	newState, diags := r.createOrUpdateMetricRoute(ctx, http.MethodPut, urlPath, requestBody, "update")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, newState)...)
}

func (r *metricRouteResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var id types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("id"), &id)...)
	if resp.Diagnostics.HasError() {
		return
	}

	urlPath := fmt.Sprintf("/v1/metrics/routes/%s", id.ValueString())
	httpResp, err := r.client.doRequest(ctx, http.MethodDelete, urlPath, map[string]interface{}{})
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to delete metric route: %s", err))
		return
	}
	defer func() { _ = httpResp.Body.Close() }()

	if httpResp.StatusCode != http.StatusNotFound {
		if err := r.client.checkResponse(httpResp); err != nil {
			resp.Diagnostics.AddError("API Error", fmt.Sprintf("Unable to delete metric route: %s", err))
			return
		}
	}
}

func (r *metricRouteResource) createOrUpdateMetricRoute(ctx context.Context, method, path string, requestBody map[string]any, operation string) (attr.Value, diag.Diagnostics) {
	var diags diag.Diagnostics

	httpResp, err := r.client.doRequest(ctx, method, path, requestBody)
	if err != nil {
		diags.AddError("Client Error", fmt.Sprintf("Unable to %s metric route: %s", operation, err))
		return nil, diags
	}
	defer func() { _ = httpResp.Body.Close() }()

	if err := r.client.checkResponse(httpResp); err != nil {
		diags.AddError("API Error", fmt.Sprintf("Unable to %s metric route: %s", operation, err))
		return nil, diags
	}

	return parseMetricRouteResponse(ctx, httpResp.Body)
}

func parseMetricRouteResponse(ctx context.Context, body io.Reader) (attr.Value, diag.Diagnostics) {
	data, diags := decodeAPIData(body)
	if diags.HasError() {
		return nil, diags
	}

	s := resource_metric_route.MetricRouteResourceSchema(ctx)
	state, d := flattenAPIValue(ctx, data, s.Type(), s.Attributes, "", false, nil)
	return state, append(diags, d...)
}
