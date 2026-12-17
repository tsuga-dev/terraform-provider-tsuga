package provider

import (
	"context"
	"fmt"
	"io"
	"net/http"

	"terraform-provider-tsuga/internal/resource_external_datastore_connection"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ resource.Resource = (*externalDatastoreConnectionResource)(nil)
var _ resource.ResourceWithConfigure = (*externalDatastoreConnectionResource)(nil)
var _ resource.ResourceWithImportState = (*externalDatastoreConnectionResource)(nil)

func NewExternalDatastoreConnectionResource() resource.Resource {
	return &externalDatastoreConnectionResource{}
}

type externalDatastoreConnectionResource struct {
	client *TsugaClient
}

func (r *externalDatastoreConnectionResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *externalDatastoreConnectionResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_external_datastore_connection"
}

func (r *externalDatastoreConnectionResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = externalDatastoreConnectionSchema(ctx)
}

func externalDatastoreConnectionSchema(ctx context.Context) schema.Schema {
	s := resource_external_datastore_connection.ExternalDatastoreConnectionResourceSchema(ctx)
	markWriteOnlySecrets(s.Attributes)
	return s
}

func (r *externalDatastoreConnectionResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *externalDatastoreConnectionResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var config types.Object
	var secretsVersion types.String

	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("secrets_version"), &secretsVersion)...)
	if resp.Diagnostics.HasError() {
		return
	}

	requestBody, diags := expandExternalDatastoreConnection(ctx, config)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	newState, diags := r.createOrUpdateExternalDatastoreConnection(ctx, http.MethodPost, "/v1/external-datastore-connections", requestBody, config, "create")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, newState)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("secrets_version"), secretsVersion)...)
}

func (r *externalDatastoreConnectionResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var id types.String
	var secretsVersion types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("id"), &id)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("secrets_version"), &secretsVersion)...)
	if resp.Diagnostics.HasError() {
		return
	}

	urlPath := fmt.Sprintf("/v1/external-datastore-connections/%s", id.ValueString())
	httpResp, err := r.client.doRequest(ctx, http.MethodGet, urlPath, nil)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read external datastore connection: %s", err))
		return
	}
	defer func() { _ = httpResp.Body.Close() }()

	if httpResp.StatusCode == http.StatusNotFound {
		resp.State.RemoveResource(ctx)
		return
	}

	if err := r.client.checkResponse(httpResp); err != nil {
		resp.Diagnostics.AddError("API Error", fmt.Sprintf("Unable to read external datastore connection: %s", err))
		return
	}

	r.readJSON(ctx, httpResp.Body, resp)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("secrets_version"), secretsVersion)...)
}

func (r *externalDatastoreConnectionResource) readJSON(ctx context.Context, body io.Reader, resp *resource.ReadResponse) {
	// The state holds only the id on import and all-null values on export, so it is a no-op prior there.
	var prior types.Object
	if resp.State.Get(ctx, &prior).HasError() {
		prior = types.ObjectNull(nil)
	}
	newState, diags := parseExternalDatastoreConnectionResponse(ctx, body, prior)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, newState)...)
}

func (r *externalDatastoreConnectionResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var config types.Object
	var id, secretsVersion types.String

	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("secrets_version"), &secretsVersion)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("id"), &id)...)
	if resp.Diagnostics.HasError() {
		return
	}

	requestBody, diags := expandExternalDatastoreConnection(ctx, config)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	urlPath := fmt.Sprintf("/v1/external-datastore-connections/%s", id.ValueString())
	newState, diags := r.createOrUpdateExternalDatastoreConnection(ctx, http.MethodPut, urlPath, requestBody, config, "update")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, newState)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("secrets_version"), secretsVersion)...)
}

func (r *externalDatastoreConnectionResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var id types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("id"), &id)...)
	if resp.Diagnostics.HasError() {
		return
	}

	urlPath := fmt.Sprintf("/v1/external-datastore-connections/%s", id.ValueString())
	httpResp, err := r.client.doRequest(ctx, http.MethodDelete, urlPath, map[string]interface{}{})
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to delete external datastore connection: %s", err))
		return
	}
	defer func() { _ = httpResp.Body.Close() }()

	if httpResp.StatusCode != http.StatusNotFound {
		if err := r.client.checkResponse(httpResp); err != nil {
			resp.Diagnostics.AddError("API Error", fmt.Sprintf("Unable to delete external datastore connection: %s", err))
			return
		}
	}
}

func (r *externalDatastoreConnectionResource) createOrUpdateExternalDatastoreConnection(ctx context.Context, method, path string, requestBody map[string]any, prior attr.Value, operation string) (attr.Value, diag.Diagnostics) {
	var diags diag.Diagnostics

	httpResp, err := r.client.doRequest(ctx, method, path, requestBody)
	if err != nil {
		diags.AddError("Client Error", fmt.Sprintf("Unable to %s external datastore connection: %s", operation, err))
		return nil, diags
	}
	defer func() { _ = httpResp.Body.Close() }()

	if err := r.client.checkResponse(httpResp); err != nil {
		diags.AddError("API Error", fmt.Sprintf("Unable to %s external datastore connection: %s", operation, err))
		return nil, diags
	}

	return parseExternalDatastoreConnectionResponse(ctx, httpResp.Body, prior)
}

// Built from the config rather than the plan: write-only secrets are only present in the config.
// secrets_version is provider-only.
func expandExternalDatastoreConnection(ctx context.Context, config attr.Value) (map[string]any, diag.Diagnostics) {
	body, diags := expandAPIObject(ctx, config)
	if diags.HasError() {
		return nil, diags
	}
	delete(body, "secretsVersion")
	return body, diags
}

// The API never returns the password or client secret: the flattened state leaves them null, as
// write-only attributes are in state. prior is the config (create, update) or the state (read): it
// keeps a configured "" from turning into null.
func parseExternalDatastoreConnectionResponse(ctx context.Context, body io.Reader, prior attr.Value) (attr.Value, diag.Diagnostics) {
	data, diags := decodeAPIData(body)
	if diags.HasError() {
		return nil, diags
	}

	s := externalDatastoreConnectionSchema(ctx)
	state, d := flattenAPIValue(ctx, data, s.Type(), s.Attributes, "", false, prior)
	return state, append(diags, d...)
}
