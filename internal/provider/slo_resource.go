package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"terraform-provider-tsuga/internal/resource_slo"
	"terraform-provider-tsuga/internal/schematype"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
)

var (
	_ resource.Resource                 = (*sloResource)(nil)
	_ resource.ResourceWithConfigure    = (*sloResource)(nil)
	_ resource.ResourceWithImportState  = (*sloResource)(nil)
	_ resource.ResourceWithUpgradeState = (*sloResource)(nil)
)

func NewSloResource() resource.Resource {
	return &sloResource{}
}

type sloResource struct {
	client *TsugaClient
}

func (r *sloResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *sloResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_slo"
}

func (r *sloResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	s := resource_slo.SloResourceSchema(ctx)
	s.Version = 2
	resp.Schema = schematype.Cache(s)
}

func (r *sloResource) UpgradeState(context.Context) map[int64]resource.StateUpgrader {
	return map[int64]resource.StateUpgrader{0: {StateUpgrader: upgradeSloState}, 1: {StateUpgrader: upgradeSloState}}
}

// v1 nested an alert's burn_rate and threshold in an object; v0 and v2 store them as plain numbers.
func upgradeSloState(_ context.Context, req resource.UpgradeStateRequest, resp *resource.UpgradeStateResponse) {
	if req.RawState == nil || req.RawState.JSON == nil {
		return
	}
	var state map[string]any
	if err := json.Unmarshal(req.RawState.JSON, &state); err != nil {
		resp.Diagnostics.AddError("Unable to upgrade SLO state", err.Error())
		return
	}
	alerts, _ := state["alerts"].([]any)
	for _, a := range alerts {
		alert, _ := a.(map[string]any)
		configuration, _ := alert["configuration"].(map[string]any)
		for _, key := range []string{"burn_rate", "threshold"} {
			if nested, ok := configuration[key].(map[string]any); ok {
				configuration[key] = nested[key]
			}
		}
	}
	raw, err := json.Marshal(state)
	if err != nil {
		resp.Diagnostics.AddError("Unable to upgrade SLO state", err.Error())
		return
	}
	resp.DynamicValue = &tfprotov6.DynamicValue{JSON: raw}
}

func (r *sloResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *sloResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan types.Object

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// No prior alerts on create: every alert is sent without an id, so the API creates them all.
	requestBody, ref, diags := buildSloRequestBody(ctx, plan, nil)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	newState, diags := r.createOrUpdateSlo(ctx, http.MethodPost, "/v1/slos", requestBody, "create", ref)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, newState)...)
}

func (r *sloResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var id types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("id"), &id)...)
	if resp.Diagnostics.HasError() {
		return
	}

	urlPath := fmt.Sprintf("/v1/slos/%s", id.ValueString())
	httpResp, err := r.client.doRequest(ctx, http.MethodGet, urlPath, nil)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read SLO: %s", err))
		return
	}
	defer func() { _ = httpResp.Body.Close() }()

	if httpResp.StatusCode == http.StatusNotFound {
		resp.State.RemoveResource(ctx)
		return
	}

	if err := r.client.checkResponse(httpResp); err != nil {
		resp.Diagnostics.AddError("API Error", fmt.Sprintf("Unable to read SLO: %s", err))
		return
	}

	r.readJSON(ctx, httpResp.Body, resp)
}

func (r *sloResource) readJSON(ctx context.Context, body io.Reader, resp *resource.ReadResponse) {
	var priorAlerts types.List
	resp.Diagnostics.Append(resp.State.GetAttribute(ctx, path.Root("alerts"), &priorAlerts)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ref, diags := expandSloAlerts(ctx, priorAlerts)
	resp.Diagnostics.Append(diags...)

	newState, diags := parseSloResponse(ctx, body, ref)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, newState)...)
}

func (r *sloResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan types.Object
	var id types.String
	var priorAlerts types.List

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("id"), &id)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("alerts"), &priorAlerts)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// The prior state's alerts let the planned ones keep their ids, matched by content, not by index.
	prior, diags := expandSloAlerts(ctx, priorAlerts)
	resp.Diagnostics.Append(diags...)
	requestBody, ref, diags := buildSloRequestBody(ctx, plan, prior)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	urlPath := fmt.Sprintf("/v1/slos/%s", id.ValueString())
	newState, diags := r.createOrUpdateSlo(ctx, http.MethodPut, urlPath, requestBody, "update", ref)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, newState)...)
}

func (r *sloResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var id types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("id"), &id)...)
	if resp.Diagnostics.HasError() {
		return
	}

	urlPath := fmt.Sprintf("/v1/slos/%s", id.ValueString())
	httpResp, err := r.client.doRequest(ctx, http.MethodDelete, urlPath, map[string]interface{}{})
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to delete SLO: %s", err))
		return
	}
	defer func() { _ = httpResp.Body.Close() }()

	if httpResp.StatusCode != http.StatusNotFound {
		if err := r.client.checkResponse(httpResp); err != nil {
			resp.Diagnostics.AddError("API Error", fmt.Sprintf("Unable to delete SLO: %s", err))
			return
		}
	}
}

func (r *sloResource) createOrUpdateSlo(ctx context.Context, method, path string, requestBody map[string]any, operation string, ref []any) (attr.Value, diag.Diagnostics) {
	var diags diag.Diagnostics

	httpResp, err := r.client.doRequest(ctx, method, path, requestBody)
	if err != nil {
		diags.AddError("Client Error", fmt.Sprintf("Unable to %s SLO: %s", operation, err))
		return nil, diags
	}
	defer func() { _ = httpResp.Body.Close() }()

	if err := r.client.checkResponse(httpResp); err != nil {
		diags.AddError("API Error", fmt.Sprintf("Unable to %s SLO: %s", operation, err))
		return nil, diags
	}

	return parseSloResponse(ctx, httpResp.Body, ref)
}

func parseSloResponse(ctx context.Context, body io.Reader, ref []any) (attr.Value, diag.Diagnostics) {
	data, diags := decodeAPIData(body)
	if diags.HasError() {
		return nil, diags
	}

	state, d := flattenSlo(ctx, data, ref)
	return state, append(diags, d...)
}

// expandSloAlerts expands an alerts list (a plan or prior state value) to API form. Alerts whose id is
// known keep it.
func expandSloAlerts(ctx context.Context, alerts types.List) ([]any, diag.Diagnostics) {
	value, ok, diags := expandAPIValue(ctx, alerts, "")
	if !ok {
		return nil, diags
	}
	list := value.([]any)
	setSloAlertTypes(list)
	return list, diags
}

// setSloAlertTypes adds the API's type discriminator, which the flat burn_rate and threshold attributes lack.
func setSloAlertTypes(alerts []any) {
	for _, a := range alerts {
		configuration, _ := a.(map[string]any)["configuration"].(map[string]any)
		if configuration == nil {
			continue
		}
		if _, ok := configuration["burnRate"]; ok {
			configuration["type"] = "burn-rate"
		} else {
			configuration["type"] = "threshold"
		}
	}
}

// buildSloRequestBody turns the planned SLO into the API request body. The API reconciles alerts by id,
// so a planned alert gets the id of the unclaimed prior alert with the same content (priority and
// configuration), which keeps an alert's identity across reorders, removals and insertions. An alert
// matching no prior one is sent without an id: the API creates it, and deletes the prior alerts that are
// no longer listed. ref is the planned alerts, for ordering the API's response.
func buildSloRequestBody(ctx context.Context, plan attr.Value, prior []any) (map[string]any, []any, diag.Diagnostics) {
	body, diags := expandAPIObject(ctx, plan)
	if diags.HasError() {
		return nil, nil, diags
	}

	alerts, _ := body["alerts"].([]any)
	if alerts == nil {
		alerts = []any{}
	}
	setSloAlertTypes(alerts)
	claimed := make([]bool, len(prior))
	for _, alert := range alerts {
		planned := alert.(map[string]any)
		for j, p := range prior {
			priorAlert := p.(map[string]any)
			id, _ := priorAlert["id"].(string)
			if claimed[j] || id == "" || !sloAlertContentEqual(priorAlert, planned) {
				continue
			}
			claimed[j] = true
			planned["id"] = id
			break
		}
	}
	body["alerts"] = alerts

	return body, alerts, diags
}

func jsonNormalize(v any) any {
	encoded, _ := json.Marshal(v)
	var normalized any
	_ = json.Unmarshal(encoded, &normalized)
	return normalized
}

// jsonSubset reports whether every key of want, recursively, is present in have with an equal value.
// Keys only in have (added by the API) are ignored.
func jsonSubset(have, want any) bool {
	w, ok := want.(map[string]any)
	if !ok {
		return reflect.DeepEqual(have, want)
	}
	h, ok := have.(map[string]any)
	if !ok {
		return false
	}
	for k, wv := range w {
		hv, ok := h[k]
		if !ok || !jsonSubset(hv, wv) {
			return false
		}
	}
	return true
}

// sloAlertContentEqual reports whether have carries all of want's content, ignoring want's server-assigned
// ids and any key the API adds to have, with numbers normalized the way they come back from the API.
func sloAlertContentEqual(have, want map[string]any) bool {
	content := make(map[string]any, len(want))
	for k, v := range want {
		if k != "id" && k != "sloId" {
			content[k] = v
		}
	}
	return jsonSubset(jsonNormalize(have), jsonNormalize(content))
}

// orderSloAlerts re-orders the API's alerts, which come back in arbitrary order, to follow ref. Each ref
// entry claims the first unclaimed API alert with its id or, when it has none yet (newly created), with
// its content. Unclaimed API alerts are appended in API order.
func orderSloAlerts(alerts []any, ref []any) []any {
	used := make([]bool, len(alerts))
	ordered := make([]any, 0, len(alerts))

	for _, r := range ref {
		want := r.(map[string]any)
		match := -1
		if id, _ := want["id"].(string); id != "" {
			for i, a := range alerts {
				if got, _ := a.(map[string]any)["id"].(string); !used[i] && got == id {
					match = i
					break
				}
			}
		}
		if match == -1 {
			for i, a := range alerts {
				if !used[i] && sloAlertContentEqual(a.(map[string]any), want) {
					match = i
					break
				}
			}
		}
		if match >= 0 {
			used[match] = true
			ordered = append(ordered, alerts[match])
		}
	}

	for i, a := range alerts {
		if !used[i] {
			ordered = append(ordered, a)
		}
	}

	return ordered
}

// flattenSlo converts the API SLO to a Terraform value of the resource schema's type.
func flattenSlo(ctx context.Context, data map[string]any, ref []any) (attr.Value, diag.Diagnostics) {
	if alerts, ok := data["alerts"].([]any); ok {
		data["alerts"] = orderSloAlerts(alerts, ref)
	}

	if _, ok := data["description"]; !ok {
		data["description"] = ""
	}

	s := resource_slo.SloResourceSchema(ctx)
	return flattenAPIValue(ctx, data, s.Type(), s.Attributes, "", false, nil)
}
