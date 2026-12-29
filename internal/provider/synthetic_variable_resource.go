package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"terraform-provider-tsuga/internal/resource_synthetic_secret"
	"terraform-provider-tsuga/internal/resource_synthetic_variable"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func NewSyntheticVariableResource() resource.Resource {
	return newSyntheticVariableResource("synthetic_variable", resource_synthetic_variable.SyntheticVariableResourceSchema, false)
}

func NewSyntheticSecretResource() resource.Resource {
	return newSyntheticVariableResource("synthetic_secret", resource_synthetic_secret.SyntheticSecretResourceSchema, true)
}

// syntheticVariableResource is both tsuga_synthetic_variable and tsuga_synthetic_secret: one API,
// where the resource type stands for isSecret, so that only the value of a secret is write-only.
// An update never sends isSecret, which leaves it unchanged.
type syntheticVariableResource struct {
	*crudResource
	isSecret bool
}

func newSyntheticVariableResource(name string, schema func(context.Context) schema.Schema, isSecret bool) resource.Resource {
	return &syntheticVariableResource{
		isSecret: isSecret,
		crudResource: &crudResource{d: crudDescriptor{
			Name:   name,
			Schema: schema,
			Create: crudOp{Method: http.MethodPost, Path: "/v1/synthetic-variables", Fields: []string{"name", "owner", "value"}, Constants: map[string]any{"isSecret": isSecret}},
			Read:   crudOp{Method: http.MethodGet, Path: "/v1/synthetic-variables/{id}"},
			Update: crudOp{Method: http.MethodPatch, Path: "/v1/synthetic-variables/{id}", Fields: []string{"name", "value"}},
			Delete: crudOp{Method: http.MethodDelete, Path: "/v1/synthetic-variables/{id}"},
		}},
	}
}

func (r *syntheticVariableResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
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
	body, err := io.ReadAll(httpResp.Body)
	if err != nil {
		resp.Diagnostics.AddError("Parse Error", fmt.Sprintf("Unable to read response body: %s", err))
		return
	}
	// An imported variable of the other kind would be managed with the wrong handling of its value.
	var variable struct {
		Data struct {
			IsSecret bool `json:"isSecret"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &variable); err == nil && variable.Data.IsSecret != r.isSecret {
		other := "tsuga_synthetic_secret"
		if r.isSecret {
			other = "tsuga_synthetic_variable"
		}
		resp.Diagnostics.AddError("Wrong resource type", fmt.Sprintf("Synthetic variable %s is not a %s: manage it with %s.", id.ValueString(), r.d.Name, other))
		return
	}
	r.readJSON(ctx, bytes.NewReader(body), resp)
}
