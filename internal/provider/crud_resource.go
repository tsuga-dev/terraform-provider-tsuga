package provider

import (
	"context"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"terraform-provider-tsuga/internal/schematype"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = (*crudResource)(nil)
	_ resource.ResourceWithConfigure   = (*crudResource)(nil)
	_ resource.ResourceWithImportState = (*crudResource)(nil)
	_ jsonResource                     = (*crudResource)(nil)
)

// crudOp is one API operation; Fields are the writable top-level request body properties (API names)
// and Constants are body properties that no attribute carries.
type crudOp struct {
	Method    string
	Path      string
	Fields    []string
	Constants map[string]any
}

// crudDescriptor drives a resource that needs no hand-written code, see tools/gen-resources.
type crudDescriptor struct {
	Name   string
	Schema func(context.Context) schema.Schema
	Create crudOp
	Read   crudOp
	Update crudOp
	Delete crudOp
}

type crudResource struct {
	d      crudDescriptor
	client *TsugaClient
}

func newCRUDResource(d crudDescriptor) resource.Resource {
	return &crudResource{d: d}
}

func (r *crudResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *crudResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_" + r.d.Name
}

func (r *crudResource) schema(ctx context.Context) schema.Schema {
	s := r.d.Schema(ctx)
	markWriteOnlySecrets(s.Attributes)
	return schematype.Cache(s)
}

func (r *crudResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = r.schema(ctx)
	id, ok := resp.Schema.Attributes["id"].(schema.StringAttribute)
	if !ok || !id.Computed || id.Required || id.Optional {
		resp.Diagnostics.AddError("Invalid Schema", r.d.Name+" requires a computed string attribute \"id\"")
	}
}

func (r *crudResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (o crudOp) url(id string) string {
	return strings.ReplaceAll(o.Path, "{id}", url.PathEscape(id))
}

func (o crudOp) project(body map[string]any) map[string]any {
	out := make(map[string]any, len(o.Fields))
	for _, f := range o.Fields {
		if v, ok := body[f]; ok {
			out[f] = v
		}
	}
	maps.Copy(out, o.Constants)
	return out
}

func (r *crudResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan, config types.Object
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	state, diags := r.write(ctx, r.d.Create, "", plan, config, "create")
	resp.Diagnostics.Append(diags...)
	if !resp.Diagnostics.HasError() {
		resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
	}
}

func (r *crudResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, config types.Object
	var id types.String
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("id"), &id)...)
	if resp.Diagnostics.HasError() {
		return
	}
	state, diags := r.write(ctx, r.d.Update, id.ValueString(), plan, config, "update")
	resp.Diagnostics.Append(diags...)
	if !resp.Diagnostics.HasError() {
		resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
	}
}

func (r *crudResource) write(ctx context.Context, op crudOp, id string, plan, config types.Object, verb string) (types.Object, diag.Diagnostics) {
	body, diags := expandAPIObject(ctx, plan)
	if diags.HasError() {
		return types.Object{}, diags
	}
	// Write-only secrets are only present in the config.
	configured, d := expandAPIObject(ctx, config)
	diags.Append(d...)
	if diags.HasError() {
		return types.Object{}, diags
	}
	fillMissing(body, configured)
	httpResp, err := r.client.doRequest(ctx, op.Method, op.url(id), op.project(body))
	if err != nil {
		diags.AddError("Client Error", fmt.Sprintf("Unable to %s %s: %s", verb, r.d.Name, err))
		return types.Object{}, diags
	}
	defer func() { _ = httpResp.Body.Close() }()
	if err := r.client.checkResponse(httpResp); err != nil {
		diags.AddError("API Error", fmt.Sprintf("Unable to %s %s: %s", verb, r.d.Name, err))
		return types.Object{}, diags
	}
	state, d := r.parse(ctx, httpResp.Body, plan)
	diags.Append(d...)
	if diags.HasError() {
		return types.Object{}, diags
	}
	state, d = keepWrittenFields(ctx, state, plan, op.Fields)
	return state, append(diags, d...)
}

// A write response may leave out a field it accepted (the value of a synthetic variable), and
// Terraform refuses a state that differs from the plan.
func keepWrittenFields(ctx context.Context, state, plan types.Object, fields []string) (types.Object, diag.Diagnostics) {
	attrs := state.Attributes()
	for name, planned := range plan.Attributes() {
		if attrs[name].IsNull() && !planned.IsNull() && !planned.IsUnknown() && slices.Contains(fields, apiName(name)) {
			attrs[name] = planned
		}
	}
	return types.ObjectValue(state.AttributeTypes(ctx), attrs)
}

func fillMissing(into, from any) {
	switch into := into.(type) {
	case map[string]any:
		from, _ := from.(map[string]any)
		for key, value := range from {
			if _, ok := into[key]; ok {
				fillMissing(into[key], value)
			} else {
				into[key] = value
			}
		}
	case []any:
		if from, ok := from.([]any); ok && len(from) == len(into) {
			for i := range into {
				fillMissing(into[i], from[i])
			}
		}
	}
}

func (r *crudResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var id types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("id"), &id)...)
	if resp.Diagnostics.HasError() {
		return
	}
	httpResp, err := r.client.doRequest(ctx, r.d.Read.Method, r.d.Read.url(id.ValueString()), nil)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read %s: %s", r.d.Name, err))
		return
	}
	defer func() { _ = httpResp.Body.Close() }()
	if httpResp.StatusCode == http.StatusNotFound {
		resp.State.RemoveResource(ctx)
		return
	}
	if err := r.client.checkResponse(httpResp); err != nil {
		resp.Diagnostics.AddError("API Error", fmt.Sprintf("Unable to read %s: %s", r.d.Name, err))
		return
	}
	r.readJSON(ctx, httpResp.Body, resp)
}

func (r *crudResource) readJSON(ctx context.Context, body io.Reader, resp *resource.ReadResponse) {
	// The state holds only the id on import and all-null values on export, so it is a no-op prior there.
	var prior types.Object
	if resp.State.Get(ctx, &prior).HasError() {
		prior = types.ObjectNull(nil)
	}
	state, diags := r.parse(ctx, body, prior)
	resp.Diagnostics.Append(diags...)
	if !resp.Diagnostics.HasError() {
		resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
	}
}

func (r *crudResource) parse(ctx context.Context, body io.Reader, prior types.Object) (types.Object, diag.Diagnostics) {
	data, diags := decodeAPIData(body)
	if diags.HasError() {
		return types.Object{}, diags
	}
	s := r.schema(ctx)
	v, d := flattenAPIValue(ctx, data, s.Type(), s.Attributes, "", false, prior)
	diags = append(diags, d...)
	if diags.HasError() {
		return types.Object{}, diags
	}
	obj, ok := v.(types.Object)
	if !ok {
		diags.AddError("Parse Error", fmt.Sprintf("unexpected %T for %s state", v, r.d.Name))
		return obj, diags
	}
	// secrets_version is provider-only (see patch-provider-code-spec.js): the API does not return it.
	if version, ok := prior.Attributes()["secrets_version"]; ok {
		attrs := obj.Attributes()
		attrs["secrets_version"] = version
		obj, d = types.ObjectValue(obj.AttributeTypes(ctx), attrs)
		diags.Append(d...)
	}
	return obj, diags
}

func (r *crudResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var id types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("id"), &id)...)
	if resp.Diagnostics.HasError() {
		return
	}
	httpResp, err := r.client.doRequest(ctx, r.d.Delete.Method, r.d.Delete.url(id.ValueString()), map[string]any{})
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to delete %s: %s", r.d.Name, err))
		return
	}
	defer func() { _ = httpResp.Body.Close() }()
	if httpResp.StatusCode != http.StatusNotFound {
		if err := r.client.checkResponse(httpResp); err != nil {
			resp.Diagnostics.AddError("API Error", fmt.Sprintf("Unable to delete %s: %s", r.d.Name, err))
		}
	}
}
