package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"terraform-provider-tsuga/internal/normalizer"
	"terraform-provider-tsuga/internal/resource_dashboard"
	"terraform-provider-tsuga/internal/schematype"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
)

var (
	_ resource.ResourceWithUpgradeState   = (*dashboardResource)(nil)
	_ resource.Resource                   = (*dashboardResource)(nil)
	_ resource.ResourceWithConfigure      = (*dashboardResource)(nil)
	_ resource.ResourceWithImportState    = (*dashboardResource)(nil)
	_ resource.ResourceWithValidateConfig = (*dashboardResource)(nil)
)

func NewDashboardResource() resource.Resource {
	return &dashboardResource{}
}

type dashboardResource struct {
	client *TsugaClient
}

// dashboardSchema is built once: the schema is large, and every request converts values against it.
var dashboardSchema = sync.OnceValue(func() schema.Schema {
	s := schematype.Cache(resource_dashboard.DashboardResourceSchema(context.Background()))
	s.Version = 1
	return s
})

func (r *dashboardResource) UpgradeState(context.Context) map[int64]resource.StateUpgrader {
	return map[int64]resource.StateUpgrader{0: {StateUpgrader: upgradeDashboardStateV0}}
}

func upgradeDashboardStateV0(_ context.Context, req resource.UpgradeStateRequest, resp *resource.UpgradeStateResponse) {
	if req.RawState == nil || len(req.RawState.JSON) == 0 {
		resp.Diagnostics.AddError("Unable to upgrade state", "The prior state of the dashboard is not JSON.")
		return
	}
	upgraded, err := upgradeDashboardStateJSON(req.RawState.JSON)
	if err != nil {
		resp.Diagnostics.AddError("Unable to upgrade state", fmt.Sprintf("Cannot read the prior state of the dashboard: %s", err))
		return
	}
	resp.DynamicValue = &tfprotov6.DynamicValue{JSON: upgraded}
}

// upgradeDashboardStateJSON rewrites a version 0 dashboard state to version 1: the variants of
// `graphs[].visualization.slo.organize_by` became one object each (`{type = "key", key = "env"}`
// is now `{key = {key = "env"}}`), the read-only `type` of the visualization blocks is gone, and
// `precision` is a string. Query value blocks lost `legend_mode`.
func upgradeDashboardStateJSON(raw []byte) ([]byte, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var state map[string]any
	if err := decoder.Decode(&state); err != nil {
		return nil, err
	}

	graphs, _ := state["graphs"].([]any)
	for _, g := range graphs {
		graph, _ := g.(map[string]any)
		visualization, _ := graph["visualization"].(map[string]any)
		for name, v := range visualization {
			block, _ := v.(map[string]any)
			delete(block, "type")
			if strings.HasPrefix(name, "query_value") {
				delete(block, "legend_mode")
			}
			if organizeBy, ok := block["organize_by"].(map[string]any); ok {
				block["organize_by"] = upgradeOrganizeBy(organizeBy)
			}
		}
		stringifyPrecision(graph)
	}

	return json.Marshal(state)
}

func upgradeOrganizeBy(old map[string]any) map[string]any {
	organizeBy := map[string]any{"key": nil, "slo": nil, "team": nil}
	if key, ok := old["key"].(string); ok {
		organizeBy["key"] = map[string]any{"key": key}
	}
	if kind, ok := old["type"].(string); ok && (kind == "slo" || kind == "team") {
		organizeBy[kind] = map[string]any{}
	}
	return organizeBy
}

func stringifyPrecision(v any) {
	switch t := v.(type) {
	case map[string]any:
		for name, child := range t {
			if n, ok := child.(json.Number); ok && name == "precision" {
				t[name] = n.String()
			} else {
				stringifyPrecision(child)
			}
		}
	case []any:
		for _, child := range t {
			stringifyPrecision(child)
		}
	}
}

func (r *dashboardResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *dashboardResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_dashboard"
}

func (r *dashboardResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = dashboardSchema()
}

func (r *dashboardResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config types.Object
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(validateDashboard(ctx, config)...)
}

// validateDashboard checks the rules the schema cannot express: graph ids, grid layout, and the
// cross-field requirements of the normalizers, y axes, query functions and formulas, wherever they
// occur in the visualizations.
func validateDashboard(ctx context.Context, config types.Object) diag.Diagnostics {
	var diags diag.Diagnostics

	graphs, ok := config.Attributes()["graphs"].(basetypes.ListValuable)
	if !ok || graphs.IsNull() || graphs.IsUnknown() {
		return diags
	}
	list, d := graphs.ToListValue(ctx)
	diags.Append(d...)

	seenIDs := make(map[string]int, len(list.Elements()))
	for i, element := range list.Elements() {
		graph, d := objectAttributes(ctx, element)
		diags.Append(d...)
		prefix := fmt.Sprintf("graphs[%d]", i)

		if id, ok := knownString(ctx, graph["id"]); ok {
			if j, seen := seenIDs[id]; seen {
				diags.AddError(
					"Duplicate graph id",
					fmt.Sprintf("graphs[%d].id and graphs[%d].id are both %q; graph ids must be unique within a dashboard.", j, i, id),
				)
			} else {
				seenIDs[id] = i
			}
		}

		visualization, d := objectAttributes(ctx, graph["visualization"])
		diags.Append(d...)
		kind := ""
		for name, v := range visualization {
			if !v.IsNull() {
				kind = name
				break
			}
		}
		layout, d := objectAttributes(ctx, graph["layout"])
		diags.Append(d...)
		diags.Append(validateGraphLayout(ctx, layout, kind, prefix+".layout")...)

		diags.Append(validateDashboardObjects(ctx, graph["visualization"], "", prefix+".visualization")...)
	}

	return diags
}

func objectAttributes(ctx context.Context, v attr.Value) (map[string]attr.Value, diag.Diagnostics) {
	o, ok := v.(basetypes.ObjectValuable)
	if !ok || v.IsNull() || v.IsUnknown() {
		return nil, nil
	}
	obj, d := o.ToObjectValue(ctx)
	return obj.Attributes(), d
}

func knownFloat(ctx context.Context, v attr.Value) (float64, bool) {
	f, ok := v.(basetypes.Float64Valuable)
	if !ok || v.IsNull() || v.IsUnknown() {
		return 0, false
	}
	n, _ := f.ToFloat64Value(ctx)
	return n.ValueFloat64(), true
}

// validateGraphLayout enforces the grid-layout constraints documented by the API but not
// expressible in the schema: 0 <= x, 0 <= y, 1 <= w <= 12, 1 <= h, x+w <= 12, and a 2x2 minimum
// size except for note widgets, which may go down to 1x1, and group widgets, which span the full
// width and may be one row tall (a collapsed group). kind is the set visualization block, or empty when the visualization is null or unknown,
// in which case the minimum size is not checked.
func validateGraphLayout(ctx context.Context, layout map[string]attr.Value, kind string, path string) diag.Diagnostics {
	var diags diag.Diagnostics
	if layout == nil {
		return diags
	}

	x, hasX := knownFloat(ctx, layout["x"])
	y, hasY := knownFloat(ctx, layout["y"])
	w, hasW := knownFloat(ctx, layout["w"])
	h, hasH := knownFloat(ctx, layout["h"])

	if hasX && x < 0 {
		diags.AddError("Invalid layout configuration", fmt.Sprintf("%s.x: must be >= 0, got %v.", path, x))
	}
	if hasY && y < 0 {
		diags.AddError("Invalid layout configuration", fmt.Sprintf("%s.y: must be >= 0, got %v.", path, y))
	}
	if hasW && (w < 1 || w > 12) {
		diags.AddError("Invalid layout configuration", fmt.Sprintf("%s.w: must be between 1 and 12, got %v.", path, w))
	}
	if hasH && h < 1 {
		diags.AddError("Invalid layout configuration", fmt.Sprintf("%s.h: must be >= 1, got %v.", path, h))
	}
	if hasX && hasW && x+w > 12 {
		diags.AddError("Invalid layout configuration", fmt.Sprintf("%s: x+w must be <= 12, got x=%v w=%v.", path, x, w))
	}

	if kind == "group" {
		if hasX && x != 0 {
			diags.AddError("Invalid layout configuration", fmt.Sprintf("%s.x: a group widget must start at 0, got %v.", path, x))
		}
		if hasW && w != 12 {
			diags.AddError("Invalid layout configuration", fmt.Sprintf("%s.w: a group widget must span the full width (12), got %v.", path, w))
		}
	}

	if kind == "" {
		return diags
	}
	minSize := 2.0
	if kind == "note" || kind == "group" {
		minSize = 1.0
	}
	if hasW && w < minSize {
		diags.AddError("Invalid layout configuration", fmt.Sprintf("%s.w: widget size must be at least %v, got %v.", path, minSize, w))
	}
	if hasH && h < minSize {
		diags.AddError("Invalid layout configuration", fmt.Sprintf("%s.h: widget size must be at least %v, got %v.", path, minSize, h))
	}

	return diags
}

// formulaQueryRefPattern finds the query references of a formula: it may only reference submitted
// queries (q1..qN where N is the number of queries), matching the API's `tsuga-formula` format rule.
var formulaQueryRefPattern = regexp.MustCompile(`\bq(\d+)\b`)

// validateDashboardObjects walks a configuration value; name is the attribute holding v (or holding
// the list v is an element of).
func validateDashboardObjects(ctx context.Context, v attr.Value, name, prefix string) diag.Diagnostics {
	var diags diag.Diagnostics

	switch t := v.(type) {
	case basetypes.ObjectValuable:
		if v.IsNull() || v.IsUnknown() {
			return diags
		}
		attrs, d := objectAttributes(ctx, t)
		diags.Append(d...)

		switch name {
		case "normalizer":
			unit, _ := attrs["unit"].(basetypes.StringValuable)
			kind, _ := attrs["type"].(basetypes.StringValuable)
			if unit != nil && kind != nil {
				u, _ := unit.ToStringValue(ctx)
				k, _ := kind.ToStringValue(ctx)
				diags.Append(normalizer.Validate(&normalizer.Model{Type: k, Unit: u}, parentPath(prefix))...)
			}
		case "functions":
			diags.Append(validateQueryFunction(ctx, attrs, prefix)...)
		case "y_axis_settings":
			diags.Append(validateYAxisSettings(ctx, attrs, prefix)...)
		}

		if queries, ok := attrs["queries"].(basetypes.ListValuable); ok && attrs["formula"] != nil {
			if formula, ok := knownString(ctx, attrs["formula"]); ok && !attrs["queries"].IsNull() && !attrs["queries"].IsUnknown() {
				list, d := queries.ToListValue(ctx)
				diags.Append(d...)
				diags.Append(validateFormulaReferences(formula, len(list.Elements()), prefix)...)
			}
		}

		for childName, child := range attrs {
			diags.Append(validateDashboardObjects(ctx, child, childName, prefix+"."+childName)...)
		}
	case basetypes.ListValuable:
		if v.IsNull() || v.IsUnknown() {
			return diags
		}
		list, d := t.ToListValue(ctx)
		diags.Append(d...)
		for i, element := range list.Elements() {
			diags.Append(validateDashboardObjects(ctx, element, name, fmt.Sprintf("%s[%d]", prefix, i))...)
		}
	}

	return diags
}

func parentPath(prefix string) string {
	for i := len(prefix) - 1; i >= 0; i-- {
		if prefix[i] == '.' {
			return prefix[:i]
		}
	}
	return prefix
}

func validateFormulaReferences(formula string, numQueries int, prefix string) diag.Diagnostics {
	var diags diag.Diagnostics
	for _, m := range formulaQueryRefPattern.FindAllStringSubmatch(formula, -1) {
		n, err := strconv.Atoi(m[1])
		if err != nil {
			n = 0 // out of range of an int, so out of range of the queries
		}
		if n < 1 || n > numQueries {
			diags.AddError(
				"Invalid formula configuration",
				fmt.Sprintf("%s.formula: references \"q%s\" but only %d queries were submitted (q1..q%d).", prefix, m[1], numQueries, numQueries),
			)
		}
	}
	return diags
}

// validateQueryFunction enforces the function-specific required parameters that the API mandates:
// `log` requires `base`, `power` requires `exponent` and `time-offset` requires `seconds`.
func validateQueryFunction(ctx context.Context, fn map[string]attr.Value, prefix string) diag.Diagnostics {
	var diags diag.Diagnostics
	kind, ok := knownString(ctx, fn["type"])
	if !ok {
		return diags
	}
	required := map[string]string{"log": "base", "power": "exponent", "time-offset": "seconds"}[kind]
	if required != "" && fn[required] != nil && fn[required].IsNull() {
		diags.AddError(
			"Invalid query function configuration",
			fmt.Sprintf("%s: the %q function requires %q.", prefix, kind, required),
		)
	}
	return diags
}

// validateYAxisSettings enforces the required-value pairs the schema cannot express: a "number"
// bound requires "value", and a "pow" scale requires "exponent".
func validateYAxisSettings(ctx context.Context, y map[string]attr.Value, prefix string) diag.Diagnostics {
	var diags diag.Diagnostics
	for _, rule := range []struct{ name, kind, field string }{
		{"min", "number", "value"}, {"max", "number", "value"}, {"scale", "pow", "exponent"},
	} {
		bound, d := objectAttributes(ctx, y[rule.name])
		diags.Append(d...)
		if kind, ok := knownString(ctx, bound["type"]); ok && kind == rule.kind && bound[rule.field] != nil && bound[rule.field].IsNull() {
			diags.AddError(
				"Invalid y-axis configuration",
				fmt.Sprintf("%s.%s: type %q requires %q.", prefix, rule.name, rule.kind, rule.field),
			)
		}
	}
	return diags
}

func (r *dashboardResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *dashboardResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan types.Object

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	requestBody, diags := buildDashboardRequestBody(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	newState, diags := r.createOrUpdateDashboard(ctx, http.MethodPost, "/v1/dashboards", requestBody, "create", plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, newState)...)
}

func (r *dashboardResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	// Read only the id from state: on import the state holds just the id.
	var id types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("id"), &id)...)
	if resp.Diagnostics.HasError() {
		return
	}

	urlPath := fmt.Sprintf("/v1/dashboards/%s", id.ValueString())
	httpResp, err := r.client.doRequest(ctx, http.MethodGet, urlPath, nil)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read dashboard: %s", err))
		return
	}
	defer func() { _ = httpResp.Body.Close() }()

	if httpResp.StatusCode == http.StatusNotFound {
		resp.State.RemoveResource(ctx)
		return
	}

	if err := r.client.checkResponse(httpResp); err != nil {
		resp.Diagnostics.AddError("API Error", fmt.Sprintf("Unable to read dashboard: %s", err))
		return
	}

	r.readJSON(ctx, httpResp.Body, resp)
}

func (r *dashboardResource) readJSON(ctx context.Context, body io.Reader, resp *resource.ReadResponse) {
	// The state holds only the id on import and all-null values on export, so it is a no-op prior there.
	var prior types.Object
	if resp.State.Get(ctx, &prior).HasError() {
		prior = types.ObjectNull(nil)
	}
	newState, diags := parseDashboardResponse(ctx, body, prior)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, newState)...)
}

func (r *dashboardResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan types.Object
	var id types.String

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("id"), &id)...)
	if resp.Diagnostics.HasError() {
		return
	}

	requestBody, diags := buildDashboardRequestBody(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	urlPath := fmt.Sprintf("/v1/dashboards/%s", id.ValueString())
	newState, diags := r.createOrUpdateDashboard(ctx, http.MethodPut, urlPath, requestBody, "update", plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, newState)...)
}

func (r *dashboardResource) createOrUpdateDashboard(ctx context.Context, method, path string, requestBody map[string]any, operation string, plan attr.Value) (attr.Value, diag.Diagnostics) {
	var diags diag.Diagnostics

	httpResp, err := r.client.doRequest(ctx, method, path, requestBody)
	if err != nil {
		diags.AddError("Client Error", fmt.Sprintf("Unable to %s dashboard: %s", operation, err))
		return nil, diags
	}
	defer func() { _ = httpResp.Body.Close() }()

	if err := r.client.checkResponse(httpResp); err != nil {
		diags.AddError("API Error", fmt.Sprintf("Unable to %s dashboard: %s", operation, err))
		return nil, diags
	}

	return parseDashboardResponse(ctx, httpResp.Body, plan)
}

func (r *dashboardResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var id types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("id"), &id)...)
	if resp.Diagnostics.HasError() {
		return
	}

	urlPath := fmt.Sprintf("/v1/dashboards/%s", id.ValueString())
	httpResp, err := r.client.doRequest(ctx, http.MethodDelete, urlPath, map[string]interface{}{})
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to delete dashboard: %s", err))
		return
	}
	defer func() { _ = httpResp.Body.Close() }()

	if httpResp.StatusCode != http.StatusNotFound {
		if err := r.client.checkResponse(httpResp); err != nil {
			resp.Diagnostics.AddError("API Error", fmt.Sprintf("Unable to delete dashboard: %s", err))
			return
		}
	}
}

func parseDashboardResponse(ctx context.Context, body io.Reader, prior attr.Value) (attr.Value, diag.Diagnostics) {
	data, diags := decodeAPIData(body)
	if diags.HasError() {
		return nil, diags
	}

	state, d := flattenDashboard(ctx, data, prior)
	return state, append(diags, d...)
}

// buildDashboardRequestBody turns the planned dashboard into the API request body.
func buildDashboardRequestBody(ctx context.Context, plan attr.Value) (map[string]any, diag.Diagnostics) {
	body, diags := expandAPIObject(ctx, plan)
	if diags.HasError() {
		return nil, diags
	}

	// Sent even when null so dropping an attribute clears it (folder, default clusters) instead of keeping it.
	for _, key := range []string{"folderId", "clusterIds"} {
		if _, ok := body[key]; !ok {
			body[key] = nil
		}
	}

	return body, diags
}

// flattenDashboard converts the API dashboard to a Terraform value of the resource schema's type.
// prior is the plan (create, update) or the state (read), or nil.
func flattenDashboard(ctx context.Context, data map[string]any, prior attr.Value) (attr.Value, diag.Diagnostics) {
	s := dashboardSchema()
	return flattenAPIValue(ctx, data, s.Type(), s.Attributes, "", false, prior)
}
