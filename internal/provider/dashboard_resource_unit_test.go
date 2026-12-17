package provider

import (
	"context"
	"encoding/json"
	"math/big"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func loadDashboardExportFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/terraform-export/fixtures.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixtures []terraformExportFixture
	if err := json.Unmarshal(data, &fixtures); err != nil {
		t.Fatal(err)
	}
	for _, f := range fixtures {
		if f.Name == name {
			return f.Resource
		}
	}
	t.Fatalf("fixture %q not found", name)
	return nil
}

// roundTripDashboard reads an API payload into state, rebuilds the request from that state, and
// returns the payload sent, having checked that it reads back to the same state, so neither
// direction drops a field or causes a perpetual diff.
func roundTripDashboard(t *testing.T, payload []byte) map[string]any {
	t.Helper()
	ctx := context.Background()

	var data map[string]any
	if err := json.Unmarshal(payload, &data); err != nil {
		t.Fatal(err)
	}
	state, diags := flattenDashboard(ctx, data, nil)
	if diags.HasError() {
		t.Fatalf("flatten: %v", diags)
	}

	sent, diags := buildDashboardRequestBody(ctx, state)
	if diags.HasError() {
		t.Fatalf("expand: %v", diags)
	}

	// The API answers with the same dashboard plus what it computes.
	response := map[string]any{"id": data["id"]}
	body, err := json.Marshal(sent)
	if err != nil {
		t.Fatal(err)
	}
	var echoed map[string]any
	if err := json.Unmarshal(body, &echoed); err != nil {
		t.Fatal(err)
	}
	for key, value := range echoed {
		response[key] = value
	}
	reread, diags := flattenDashboard(ctx, response, nil)
	if diags.HasError() {
		t.Fatalf("re-flatten: %v", diags)
	}
	if !reread.Equal(state) {
		t.Fatal("state read back from the request differs from the original state")
	}
	return sent
}

// TestDashboardGraphs_APIRoundTrip does it for every widget type of an API payload, and checks the
// request matches the payload.
func TestDashboardGraphs_APIRoundTrip(t *testing.T) {
	payload := loadDashboardExportFixture(t, "dashboard-widgets")
	sent := roundTripDashboard(t, payload)

	var want struct {
		Graphs []struct {
			Visualization any `json:"visualization"`
		} `json:"graphs"`
	}
	if err := json.Unmarshal(payload, &want); err != nil {
		t.Fatal(err)
	}
	graphs, _ := sent["graphs"].([]any)
	if len(graphs) != len(want.Graphs) {
		t.Fatalf("expected %d graphs, got %d", len(want.Graphs), len(graphs))
	}
	for i := range want.Graphs {
		got := graphs[i].(map[string]any)["visualization"]
		if !reflect.DeepEqual(want.Graphs[i].Visualization, got) {
			wantJSON, _ := json.Marshal(want.Graphs[i].Visualization)
			gotJSON, _ := json.Marshal(got)
			t.Errorf("graph %d visualization request differs from API payload:\nwant %s\ngot  %s", i, wantJSON, gotJSON)
		}
	}
}

func TestDashboardEventsOverlay_RoundTrips(t *testing.T) {
	payload := []byte(`{
	  "id": "d1", "name": "dash", "owner": "team-1",
	  "graphs": [{
	    "id": "g1",
	    "visualization": {
	      "type": "timeseries", "source": "logs",
	      "queries": [{"aggregate": {"type": "count"}}],
	      "precision": 2,
	      "eventsOverlay": {"type": "ongoing-alerts", "alertTypes": ["monitor"], "filters": {"team": ["t1"]}}
	    }
	  }, {
	    "id": "g2",
	    "visualization": {"type": "group"}
	  }]
	}`)
	sent := roundTripDashboard(t, payload)

	var want map[string]any
	if err := json.Unmarshal(payload, &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(want["graphs"], sent["graphs"]) {
		wantJSON, _ := json.Marshal(want["graphs"])
		gotJSON, _ := json.Marshal(sent["graphs"])
		t.Fatalf("graphs differ:\nwant %s\ngot  %s", wantJSON, gotJSON)
	}
}

func TestBuildDashboardRequestBody_ClearsOptionalDefaults(t *testing.T) {
	payload := []byte(`{"id": "d1", "name": "dash", "owner": "team-1", "graphs": [{"id": "g1", "visualization": {"type": "note", "note": "hi"}}]}`)
	sent := roundTripDashboard(t, payload)

	for _, key := range []string{"folderId", "clusterIds"} {
		if value, ok := sent[key]; !ok || value != nil {
			t.Errorf("expected %s to be sent as null, got %v (present: %v)", key, value, ok)
		}
	}
	if _, ok := sent["id"]; ok {
		t.Error("the id belongs to the URL, not the body")
	}
}

func TestFlattenDashboard_UnknownVisualizationTypeWarns(t *testing.T) {
	data := map[string]any{
		"id": "d1", "name": "dash", "owner": "team-1",
		"graphs": []any{map[string]any{"id": "g1", "visualization": map[string]any{"type": "hologram"}}},
	}
	if _, diags := flattenDashboard(context.Background(), data, nil); diags.HasError() || diags.WarningsCount() == 0 {
		t.Fatalf("expected a warning for an unsupported visualization type, got %v", diags)
	}
}

// withAttrs builds an object value from the given attributes; every other attribute is null.
func withAttrs(obj tftypes.Object, attrs map[string]tftypes.Value) tftypes.Value {
	all := make(map[string]tftypes.Value, len(obj.AttributeTypes))
	for name, at := range obj.AttributeTypes {
		if v, ok := attrs[name]; ok {
			all[name] = v
		} else {
			all[name] = tftypes.NewValue(at, nil)
		}
	}
	return tftypes.NewValue(obj, all)
}

func num(n float64) tftypes.Value { return tftypes.NewValue(tftypes.Number, big.NewFloat(n)) }
func dstr(s string) tftypes.Value { return tftypes.NewValue(tftypes.String, s) }

// validateDashboardGraphs runs ValidateConfig (schema -> tfsdk.Config -> ValidateConfig) on a
// dashboard whose graphs are built by build from the schema's own types, as terraform_export.go does.
func validateDashboardGraphs(t *testing.T, build func(graph, visualization tftypes.Object) []tftypes.Value) resource.ValidateConfigResponse {
	t.Helper()
	ctx := context.Background()
	r := &dashboardResource{}

	var sr resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &sr)

	objectType := sr.Schema.Type().TerraformType(ctx).(tftypes.Object)
	graphsListType := objectType.AttributeTypes["graphs"].(tftypes.List)
	graphObjType := graphsListType.ElementType.(tftypes.Object)
	visObjType := graphObjType.AttributeTypes["visualization"].(tftypes.Object)

	topVal := withAttrs(objectType, map[string]tftypes.Value{
		"name":   dstr("dash"),
		"owner":  dstr("team-1"),
		"graphs": tftypes.NewValue(graphsListType, build(graphObjType, visObjType)),
	})

	var resp resource.ValidateConfigResponse
	r.ValidateConfig(ctx, resource.ValidateConfigRequest{
		Config: tfsdk.Config{Schema: sr.Schema, Raw: topVal},
	}, &resp)
	return resp
}

func requireDiagnostic(t *testing.T, resp resource.ValidateConfigResponse, want string) {
	t.Helper()
	for _, d := range resp.Diagnostics {
		if strings.Contains(d.Detail(), want) {
			return
		}
	}
	t.Fatalf("expected a diagnostic containing %q, got: %v", want, resp.Diagnostics)
}

func noteGraph(graph, visualization tftypes.Object, id string, layout map[string]tftypes.Value) tftypes.Value {
	noteType := visualization.AttributeTypes["note"].(tftypes.Object)
	overrides := map[string]tftypes.Value{
		"id":            dstr(id),
		"visualization": withAttrs(visualization, map[string]tftypes.Value{"note": withAttrs(noteType, map[string]tftypes.Value{"note": dstr("hello")})}),
	}
	if layout != nil {
		overrides["layout"] = withAttrs(graph.AttributeTypes["layout"].(tftypes.Object), layout)
	}
	return withAttrs(graph, overrides)
}

func TestValidateConfig_RejectsLayoutViolation(t *testing.T) {
	resp := validateDashboardGraphs(t, func(graph, visualization tftypes.Object) []tftypes.Value {
		return []tftypes.Value{noteGraph(graph, visualization, "g1", map[string]tftypes.Value{"x": num(11), "y": num(0), "w": num(5), "h": num(2)})}
	})
	requireDiagnostic(t, resp, "x+w must be <= 12")
}

func TestValidateConfig_NoteWidgetAllowsOneByOne(t *testing.T) {
	resp := validateDashboardGraphs(t, func(graph, visualization tftypes.Object) []tftypes.Value {
		return []tftypes.Value{noteGraph(graph, visualization, "g1", map[string]tftypes.Value{"x": num(0), "y": num(0), "w": num(1), "h": num(1)})}
	})
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
}

func TestValidateConfig_GroupWidgetAllowsOneRow(t *testing.T) {
	resp := validateDashboardGraphs(t, func(graph, visualization tftypes.Object) []tftypes.Value {
		return []tftypes.Value{groupGraph(graph, visualization, map[string]tftypes.Value{"x": num(0), "y": num(0), "w": num(12), "h": num(1)})}
	})
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
}

func TestValidateConfig_RejectsMinimumSizeOutsideNotesAndGroups(t *testing.T) {
	resp := validateDashboardGraphs(t, func(graph, visualization tftypes.Object) []tftypes.Value {
		timeseriesType := visualization.AttributeTypes["timeseries"].(tftypes.Object)
		return []tftypes.Value{withAttrs(graph, map[string]tftypes.Value{
			"id":            dstr("g1"),
			"layout":        withAttrs(graph.AttributeTypes["layout"].(tftypes.Object), map[string]tftypes.Value{"x": num(0), "y": num(0), "w": num(2), "h": num(1)}),
			"visualization": withAttrs(visualization, map[string]tftypes.Value{"timeseries": withAttrs(timeseriesType, map[string]tftypes.Value{"source": dstr("logs")})}),
		})}
	})
	requireDiagnostic(t, resp, "widget size must be at least 2")
}

func groupGraph(graph, visualization tftypes.Object, layout map[string]tftypes.Value) tftypes.Value {
	groupType := visualization.AttributeTypes["group"].(tftypes.Object)
	return withAttrs(graph, map[string]tftypes.Value{
		"id":            dstr("g1"),
		"layout":        withAttrs(graph.AttributeTypes["layout"].(tftypes.Object), layout),
		"visualization": withAttrs(visualization, map[string]tftypes.Value{"group": withAttrs(groupType, nil)}),
	})
}

func TestValidateConfig_RejectsDuplicateGraphIDs(t *testing.T) {
	resp := validateDashboardGraphs(t, func(graph, visualization tftypes.Object) []tftypes.Value {
		return []tftypes.Value{noteGraph(graph, visualization, "g1", nil), noteGraph(graph, visualization, "g1", nil)}
	})
	requireDiagnostic(t, resp, "graph ids must be unique")
}

// seriesGraph builds a timeseries widget whose visualization attributes are overridden by series.
func seriesGraph(graph, visualization tftypes.Object, series map[string]tftypes.Value) tftypes.Value {
	timeseriesType := visualization.AttributeTypes["timeseries"].(tftypes.Object)
	base := map[string]tftypes.Value{"source": dstr("logs")}
	for k, v := range series {
		base[k] = v
	}
	return withAttrs(graph, map[string]tftypes.Value{
		"id":            dstr("g1"),
		"visualization": withAttrs(visualization, map[string]tftypes.Value{"timeseries": withAttrs(timeseriesType, base)}),
	})
}

func timeseriesTypes(visualization tftypes.Object) tftypes.Object {
	return visualization.AttributeTypes["timeseries"].(tftypes.Object)
}

func queriesOf(timeseries tftypes.Object, queries ...map[string]tftypes.Value) tftypes.Value {
	listType := timeseries.AttributeTypes["queries"].(tftypes.List)
	elems := make([]tftypes.Value, 0, len(queries))
	for _, q := range queries {
		elems = append(elems, withAttrs(listType.ElementType.(tftypes.Object), q))
	}
	return tftypes.NewValue(listType, elems)
}

func countAggregate(query tftypes.Object) tftypes.Value {
	aggregate := query.AttributeTypes["aggregate"].(tftypes.Object)
	return withAttrs(aggregate, map[string]tftypes.Value{
		"count": withAttrs(aggregate.AttributeTypes["count"].(tftypes.Object), nil),
	})
}

func TestValidateConfig_FormulaMayOnlyReferenceSubmittedQueries(t *testing.T) {
	for formula, valid := range map[string]bool{"q1 + q2": true, "q1 + q3": false, "q0": false, "aq3": true} {
		resp := validateDashboardGraphs(t, func(graph, visualization tftypes.Object) []tftypes.Value {
			ts := timeseriesTypes(visualization)
			query := ts.AttributeTypes["queries"].(tftypes.List).ElementType.(tftypes.Object)
			q := map[string]tftypes.Value{"aggregate": countAggregate(query)}
			return []tftypes.Value{seriesGraph(graph, visualization, map[string]tftypes.Value{
				"queries": queriesOf(ts, q, q),
				"formula": dstr(formula),
			})}
		})
		if got := !resp.Diagnostics.HasError(); got != valid {
			t.Errorf("formula %q: expected valid=%v, got diagnostics %v", formula, valid, resp.Diagnostics)
		}
	}
}

func TestValidateConfig_QueryFunctionsRequireTheirParameter(t *testing.T) {
	for fn, parameter := range map[string]string{"log": "base", "power": "exponent", "time-offset": "seconds"} {
		resp := validateDashboardGraphs(t, func(graph, visualization tftypes.Object) []tftypes.Value {
			ts := timeseriesTypes(visualization)
			query := ts.AttributeTypes["queries"].(tftypes.List).ElementType.(tftypes.Object)
			functions := query.AttributeTypes["functions"].(tftypes.List)
			q := map[string]tftypes.Value{
				"aggregate": countAggregate(query),
				"functions": tftypes.NewValue(functions, []tftypes.Value{
					withAttrs(functions.ElementType.(tftypes.Object), map[string]tftypes.Value{"type": dstr(fn)}),
				}),
			}
			return []tftypes.Value{seriesGraph(graph, visualization, map[string]tftypes.Value{"queries": queriesOf(ts, q)})}
		})
		requireDiagnostic(t, resp, "requires \""+parameter+"\"")
	}
}

func TestValidateConfig_YAxisBoundsRequireTheirValue(t *testing.T) {
	resp := validateDashboardGraphs(t, func(graph, visualization tftypes.Object) []tftypes.Value {
		ts := timeseriesTypes(visualization)
		yAxis := ts.AttributeTypes["y_axis_settings"].(tftypes.Object)
		bound := func(name, kind string) tftypes.Value {
			return withAttrs(yAxis.AttributeTypes[name].(tftypes.Object), map[string]tftypes.Value{"type": dstr(kind)})
		}
		return []tftypes.Value{seriesGraph(graph, visualization, map[string]tftypes.Value{
			"y_axis_settings": withAttrs(yAxis, map[string]tftypes.Value{
				"min": bound("min", "number"), "max": bound("max", "auto"), "scale": bound("scale", "pow"),
				"always_include_zero": tftypes.NewValue(tftypes.Bool, false),
			}),
		})}
	})
	requireDiagnostic(t, resp, "y_axis_settings.min: type \"number\" requires \"value\"")
	requireDiagnostic(t, resp, "y_axis_settings.scale: type \"pow\" requires \"exponent\"")
}

func TestValidateConfig_NormalizerUnitRules(t *testing.T) {
	for _, tc := range []struct {
		kind, unit string
		valid      bool
	}{{"duration", "", false}, {"duration", "ms", true}, {"duration", "parsecs", false}, {"percent", "", true}} {
		resp := validateDashboardGraphs(t, func(graph, visualization tftypes.Object) []tftypes.Value {
			ts := timeseriesTypes(visualization)
			normalizer := ts.AttributeTypes["normalizer"].(tftypes.Object)
			fields := map[string]tftypes.Value{"type": dstr(tc.kind)}
			if tc.unit != "" {
				fields["unit"] = dstr(tc.unit)
			}
			return []tftypes.Value{seriesGraph(graph, visualization, map[string]tftypes.Value{"normalizer": withAttrs(normalizer, fields)})}
		})
		if got := !resp.Diagnostics.HasError(); got != tc.valid {
			t.Errorf("%s/%q: expected valid=%v, got diagnostics %v", tc.kind, tc.unit, tc.valid, resp.Diagnostics)
		}
	}
}

func TestValidateConfig_UnknownValuesSkipChecks(t *testing.T) {
	resp := validateDashboardGraphs(t, func(graph, visualization tftypes.Object) []tftypes.Value {
		ts := timeseriesTypes(visualization)
		normalizer := ts.AttributeTypes["normalizer"].(tftypes.Object)
		return []tftypes.Value{seriesGraph(graph, visualization, map[string]tftypes.Value{
			"normalizer": withAttrs(normalizer, map[string]tftypes.Value{
				"type": dstr("duration"),
				"unit": tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
			}),
		})}
	})
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
}

func TestUpgradeDashboardStateJSON(t *testing.T) {
	old := `{"id":"d1","graphs":[
		{"id":"a","visualization":{"slo":{"type":"slo","precision":2,"organize_by":{"type":"key","key":"env"}}}},
		{"id":"b","visualization":{"slo":{"type":"slo","organize_by":{"type":"team","key":null}}}},
		{"id":"c","visualization":{"note":{"type":"note","note":"x"}}},
		{"id":"d","visualization":{"query_value":{"type":"query-value","legend_mode":null},"query_value_promql":{"legend_mode":"table"},"timeseries":{"legend_mode":"table"}}}]}`
	want := `{"id":"d1","graphs":[
		{"id":"a","visualization":{"slo":{"precision":"2","organize_by":{"key":{"key":"env"},"slo":null,"team":null}}}},
		{"id":"b","visualization":{"slo":{"organize_by":{"key":null,"slo":null,"team":{}}}}},
		{"id":"c","visualization":{"note":{"note":"x"}}},
		{"id":"d","visualization":{"query_value":{},"query_value_promql":{},"timeseries":{"legend_mode":"table"}}}]}`

	got, err := upgradeDashboardStateJSON([]byte(old))
	if err != nil {
		t.Fatal(err)
	}
	var gotValue, wantValue any
	if err := json.Unmarshal(got, &gotValue); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(want), &wantValue); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gotValue, wantValue) {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestFlattenAPIValue_KeepsEmptyListOnlyWhenPriorIsEmpty(t *testing.T) {
	ctx := context.Background()
	typ := types.ListType{ElemType: types.StringType}

	empty, _ := flattenAPIValue(ctx, []any{}, typ, nil, "", true, types.ListValueMust(types.StringType, nil))
	if empty.IsNull() {
		t.Error("an empty list planned as [] must stay empty")
	}
	if got, _ := flattenAPIValue(ctx, []any{}, typ, nil, "", true, types.ListNull(types.StringType)); !got.IsNull() {
		t.Error("with a null prior, an empty list must read as null")
	}
	if got, _ := flattenAPIValue(ctx, []any{}, typ, nil, "", true, nil); !got.IsNull() {
		t.Error("without a prior, an empty list must read as null")
	}
}

// TestCustomLinkURLPattern checks the schema carries the API's pattern for custom link URLs.
func TestCustomLinkURLPattern(t *testing.T) {
	ctx := context.Background()
	var sr resource.SchemaResponse
	(&dashboardResource{}).Schema(ctx, resource.SchemaRequest{}, &sr)

	graphs := sr.Schema.Attributes["graphs"].(schema.ListNestedAttribute)
	timeseries := graphs.NestedObject.Attributes["visualization"].(schema.SingleNestedAttribute).Attributes["timeseries"].(schema.SingleNestedAttribute)
	url := timeseries.Attributes["custom_link"].(schema.SingleNestedAttribute).Attributes["url"].(schema.StringAttribute)

	for link, valid := range map[string]bool{
		"https://example.com/services/{{group.service.name}}": true,
		"http://example.com/?q=a":                             true,
		"ftp://example.com":                                   false,
		"https://example.com/{service}":                       false,
		"https://example.com/{{service}}":                     false,
		"https://example.com/a b":                             false,
	} {
		var diags diag.Diagnostics
		for _, v := range url.Validators {
			resp := validator.StringResponse{}
			v.ValidateString(ctx, validator.StringRequest{ConfigValue: types.StringValue(link)}, &resp)
			diags.Append(resp.Diagnostics...)
		}
		if got := !diags.HasError(); got != valid {
			t.Errorf("%q: expected valid=%v, got %v", link, valid, diags)
		}
	}
}
