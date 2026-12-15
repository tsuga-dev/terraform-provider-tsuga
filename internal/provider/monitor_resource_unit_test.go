package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"terraform-provider-tsuga/internal/resource_monitor"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

func flattenJSON(t *testing.T, raw string) attr.Value {
	t.Helper()
	return flattenJSONWithPrior(t, raw, nil)
}

func flattenJSONWithPrior(t *testing.T, raw string, prior attr.Value) attr.Value {
	t.Helper()
	v, diags := flattenMonitor(context.Background(), decodeJSON(t, raw), prior)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	return v
}

// planJSON is the plan of a configuration that sets the monitor's fields in raw, links included.
func planJSON(t *testing.T, raw string) attr.Value {
	t.Helper()
	s := resource_monitor.MonitorResourceSchema(context.Background())
	v, diags := flattenAPIValue(context.Background(), decodeJSON(t, raw), s.Type(), s.Attributes, "", false, nil)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	return v
}

// withEmptyLinks returns the plan of a certificate-expiry monitor with `links = []`, which planJSON
// would read as null.
func withEmptyLinks(t *testing.T, plan attr.Value) attr.Value {
	t.Helper()
	ctx := context.Background()
	configuration := priorAttributes(ctx, plan)["configuration"]
	variant := withEmptyList(t, priorAttributes(ctx, configuration)["certificate_expiry"], "links")
	return withAttribute(t, plan, "configuration", withAttribute(t, configuration, "certificate_expiry", variant))
}

func decodeJSON(t *testing.T, raw string) map[string]any {
	t.Helper()
	var data map[string]any
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		t.Fatal(err)
	}
	return data
}

// withEmptyList returns object with its list attribute `name` set to `[]`, which flattenJSON would
// read as null.
func withEmptyList(t *testing.T, object attr.Value, name string) attr.Value {
	t.Helper()
	ctx := context.Background()
	listType := priorAttributes(ctx, object)[name].Type(ctx).(basetypes.ListTypable)
	empty, d := listType.ValueFromList(ctx, types.ListValueMust(listType.(attr.TypeWithElementType).ElementType(), []attr.Value{}))
	if d.HasError() {
		t.Fatal(d)
	}
	return withAttribute(t, object, name, empty)
}

func withAttribute(t *testing.T, object attr.Value, name string, value attr.Value) attr.Value {
	t.Helper()
	ctx := context.Background()
	obj, d := object.(basetypes.ObjectValuable).ToObjectValue(ctx)
	attrs := maps.Clone(obj.Attributes())
	attrs[name] = value
	out, d2 := object.Type(ctx).(basetypes.ObjectTypable).ValueFromObject(ctx, types.ObjectValueMust(obj.AttributeTypes(ctx), attrs))
	if d.Append(d2...); d.HasError() {
		t.Fatal(d)
	}
	return out
}

func withListElement(t *testing.T, list attr.Value, index int, value attr.Value) attr.Value {
	t.Helper()
	ctx := context.Background()
	l, d := list.(basetypes.ListValuable).ToListValue(ctx)
	elems := slices.Clone(l.Elements())
	elems[index] = value
	out, d2 := list.Type(ctx).(basetypes.ListTypable).ValueFromList(ctx, types.ListValueMust(l.ElementType(ctx), elems))
	if d.Append(d2...); d.HasError() {
		t.Fatal(d)
	}
	return out
}

func requestJSON(t *testing.T, plan attr.Value) map[string]any {
	t.Helper()
	return requestJSONWithState(t, plan, nil)
}

// requestJSONWithState is the request body of an update from state to plan.
func requestJSONWithState(t *testing.T, plan, state attr.Value) map[string]any {
	t.Helper()
	body, diags := buildMonitorRequestBody(context.Background(), plan, state)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(encoded, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

const thresholdMonitor = `{
  "id": "monitor-1", "name": "Errors", "owner": "team-1", "priority": 3, "permissions": "all",
  "clusterIds": [],
  "configuration": {
    "type": "%s",
    "conditions": [{"formula": "q1", "operator": "greater_than", "threshold": 10.5}],
    "noDataBehavior": "resolve", "timeframe": 5, "aggregationAlertLogic": "no_aggregation",
    "groupByFields": [{"fields": ["service"], "limit": 10}],
    "queries": [{
      "filter": "level:error",
      "aggregate": {"type": "percentile", "field": "duration", "percentile": 99},
      "functions": [{"type": "rate"}, {"type": "time-offset", "seconds": 60}, {"type": "log", "base": 2}],
      "fill": {"mode": {"type": "zero"}},
      "timeAggregate": "max"
    }]
  }
}`

func TestMonitorRoundTrip_Threshold(t *testing.T) {
	for _, kind := range []string{"metric", "log", "trace"} {
		t.Run(kind, func(t *testing.T) {
			raw := fmt.Sprintf(thresholdMonitor, kind)
			state := flattenJSON(t, raw)

			var want map[string]any
			if err := json.Unmarshal([]byte(raw), &want); err != nil {
				t.Fatal(err)
			}
			delete(want, "id")
			want["folderId"] = nil

			if got := requestJSON(t, state); !reflect.DeepEqual(got, want) {
				t.Fatalf("round trip mismatch\n got: %#v\nwant: %#v", got, want)
			}
		})
	}
}

func TestMonitorRoundTrip_UnionVariantsNeedNoCode(t *testing.T) {
	// A variant the generated schema knows flattens and expands without any per-type code.
	raw := `{"id": "m", "name": "n", "owner": "o", "priority": 1, "permissions": "all",
	  "configuration": {"type": "log-error-pattern-increase", "aggregationAlertLogic": "each", "noDataBehavior": "resolve",
	    "filter": {"env": "prod", "teamIds": ["t1"]}}}`
	state := flattenJSON(t, raw)

	got := requestJSON(t, state)["configuration"]
	want := map[string]any{
		"type": "log-error-pattern-increase", "aggregationAlertLogic": "each", "noDataBehavior": "resolve",
		"filter": map[string]any{"env": "prod", "teamIds": []any{"t1"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("configuration = %#v, want %#v", got, want)
	}
}

func TestMonitorFlatten_UnknownTypeWarns(t *testing.T) {
	var data map[string]any
	_ = json.Unmarshal([]byte(`{"id": "m", "configuration": {"type": "does-not-exist"}}`), &data)
	if _, diags := flattenMonitor(context.Background(), data, nil); diags.HasError() || diags.WarningsCount() == 0 {
		t.Fatalf("expected a warning for an unsupported configuration type, got %v", diags)
	}
}

func TestMonitorExpand_AnomalyConditionTypePlaceholder(t *testing.T) {
	raw := `{"id": "m", "name": "n", "owner": "o", "priority": 1, "permissions": "all",
	  "configuration": {"type": "anomaly-trace", "condition": {"formula": "q1"},
	    "noDataBehavior": "resolve", "timeframe": 15, "groupByFields": [],
	    "queries": [{"filter": "*", "aggregate": {"type": "count"}}]}}`
	state := flattenJSON(t, raw)

	condition := requestJSON(t, state)["configuration"].(map[string]any)["condition"].(map[string]any)
	if condition["conditionType"] != anomalyConditionTypePlaceholder {
		t.Fatalf("conditionType = %#v, want placeholder", condition["conditionType"])
	}
}

func TestMonitorExpand_FolderId(t *testing.T) {
	base := `{"id": "m", "name": "n", "owner": "o", "priority": 1, "permissions": "all"%s,
	  "configuration": {"type": "certificate-expiry", "warnBeforeInDays": 15, "aggregationAlertLogic": "each", "noDataBehavior": "resolve"}}`

	unfiled := requestJSON(t, flattenJSON(t, fmt.Sprintf(base, "")))
	if v, ok := unfiled["folderId"]; !ok || v != nil {
		t.Fatalf("folderId = %#v (present: %v), want explicit null", v, ok)
	}
	if got := requestJSON(t, flattenJSON(t, fmt.Sprintf(base, `, "folderId": "folder-1"`)))["folderId"]; got != "folder-1" {
		t.Fatalf("folderId = %#v, want folder-1", got)
	}
}

func TestMonitorExpand_DashboardId(t *testing.T) {
	monitor := func(dashboardID, links string) attr.Value {
		fields := ""
		if dashboardID != "" {
			fields = fmt.Sprintf(`, "dashboardId": %q`, dashboardID)
		}
		if links != "" {
			links = `, "links": ` + links
		}
		return planJSON(t, fmt.Sprintf(`{"id": "m", "name": "n", "owner": "o", "priority": 1, "permissions": "all"%s,
		  "configuration": {"type": "certificate-expiry", "warnBeforeInDays": 15, "aggregationAlertLogic": "each", "noDataBehavior": "resolve"%s}}`,
			fields, links))
	}
	const checkoutLink = `[{"type": "dashboard", "label": "Checkout", "dashboardId": "dash-1"}]`
	const leftOut = "left out"

	for _, tc := range []struct {
		name  string
		plan  attr.Value
		state attr.Value
		want  any
	}{
		{"dashboard_id set", monitor("dash-1", ""), nil, "dash-1"},
		// Left out, an update keeps the dashboard set in the Tsuga app.
		{"create without dashboard_id", monitor("", ""), nil, leftOut},
		{"update of a monitor that never had dashboard_id", monitor("", ""), monitor("", ""), leftOut},
		{"dashboard_id removed", monitor("", ""), monitor("dash-1", ""), nil},
		// Their first dashboard link then decides the monitor's dashboard.
		{"links without dashboard_id", monitor("", checkoutLink), nil, nil},
		{"links = [] without dashboard_id", withEmptyLinks(t, monitor("", "")), monitor("", ""), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, sent := requestJSONWithState(t, tc.plan, tc.state)["dashboardId"]
			if !sent {
				got = leftOut
			}
			if got != tc.want {
				t.Fatalf("dashboardId = %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestMonitorFlatten_DashboardOnlyWhenConfigured(t *testing.T) {
	ctx := context.Background()
	monitor := func(dashboardID string) string {
		fields := ""
		if dashboardID != "" {
			fields = fmt.Sprintf(`, "dashboardId": %q`, dashboardID)
		}
		return `{"id": "m", "name": "n", "owner": "o", "priority": 1, "permissions": "all"` + fields + `,
		  "configuration": {"type": "certificate-expiry", "warnBeforeInDays": 15, "aggregationAlertLogic": "each", "noDataBehavior": "resolve"}}`
	}
	// The monitor's dashboard, set in the Tsuga app or by the first dashboard link of its links.
	response := monitor("dash-1")

	for _, tc := range []struct {
		name  string
		prior attr.Value
		want  attr.Value
	}{
		{"import (state with only the id)", planJSON(t, `{"id": "m"}`), types.StringNull()},
		{"configuration without dashboard_id", planJSON(t, monitor("")), types.StringNull()},
		{"configuration with dashboard_id", planJSON(t, monitor("dash-1")), types.StringValue("dash-1")},
		{"dashboard_id from another resource", withAttribute(t, planJSON(t, monitor("")), "dashboard_id", types.StringUnknown()), types.StringValue("dash-1")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := priorAttributes(ctx, flattenJSONWithPrior(t, response, tc.prior))["dashboard_id"]; !got.Equal(tc.want) {
				t.Fatalf("dashboard_id = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestMonitorRoundTrip_Links(t *testing.T) {
	links := `[
	  {"type": "dashboard", "label": "Linked dashboard", "dashboardId": "dash-1"},
	  {"type": "log-patterns", "label": "Error patterns", "query": "level:error"},
	  {"type": "metrics", "label": "Latency", "formula": "q1",
	    "queries": [{"filter": "service:checkout", "aggregate": {"type": "percentile", "field": "duration", "percentile": 99}}]},
	  {"type": "url", "label": "Runbook", "url": "https://example.com/runbook"}
	]`
	raw := fmt.Sprintf(`{"id": "m", "name": "n", "owner": "o", "priority": 1, "permissions": "all", "dashboardId": "dash-1",
	  "configuration": {"type": "certificate-expiry", "warnBeforeInDays": 15, "aggregationAlertLogic": "each", "noDataBehavior": "resolve",
	    "links": %s}}`, links)

	var want any
	if err := json.Unmarshal([]byte(links), &want); err != nil {
		t.Fatal(err)
	}
	if got := requestJSON(t, flattenJSONWithPrior(t, raw, planJSON(t, raw)))["configuration"].(map[string]any)["links"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("links round trip mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestMonitorFlatten_LinksOnlyWhenConfigured(t *testing.T) {
	monitor := func(links string) string {
		if links != "" {
			links = `, "links": ` + links
		}
		return `{"id": "m", "name": "n", "owner": "o", "priority": 1, "permissions": "all", "dashboardId": "dash-1",
		  "configuration": {"type": "certificate-expiry", "warnBeforeInDays": 15, "aggregationAlertLogic": "each", "noDataBehavior": "resolve"` + links + `}}`
	}
	dashboardLink := `{"type": "dashboard", "label": "Linked dashboard", "dashboardId": "dash-1"}`
	uiLink := `{"type": "url", "label": "Runbook", "url": "https://example.com/runbook"}`
	// The API added the dashboard link and someone added the runbook in the UI.
	response := monitor("[" + dashboardLink + ", " + uiLink + "]")

	for _, tc := range []struct {
		name      string
		response  string
		prior     attr.Value
		wantLinks int // -1 for null
	}{
		{"import (state with only the id)", response, planJSON(t, `{"id": "m"}`), -1},
		{"configuration without links", response, planJSON(t, monitor("")), -1},
		{"configuration with links", response, planJSON(t, monitor("["+dashboardLink+"]")), 2},
		{"links = []", monitor("[]"), withEmptyLinks(t, planJSON(t, monitor(""))), 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			configuration := priorAttributes(ctx, priorAttributes(ctx, flattenJSONWithPrior(t, tc.response, tc.prior))["configuration"])
			links := priorAttributes(ctx, configuration["certificate_expiry"])["links"]
			got := -1
			if !links.IsNull() {
				got = len(priorElements(ctx, links))
			}
			if got != tc.wantLinks {
				t.Fatalf("links = %v, want %d elements (-1 for null)", links, tc.wantLinks)
			}
		})
	}
}

// A computed `links` makes Terraform plan an update on every run for a monitor whose configuration
// leaves `links` out while the monitor has links, such as the one Tsuga adds for `dashboard_id`, with
// `pause_until` shown as known after apply. Outside an export, flattenMonitor reads back links only
// when the plan or state sets them, so `links` stays optional without being computed.
func TestMonitorSchema_LinksNotComputed(t *testing.T) {
	configuration := resource_monitor.MonitorResourceSchema(context.Background()).Attributes["configuration"].(schema.SingleNestedAttribute)
	variantsWithLinks := 0
	for name, variant := range configuration.Attributes {
		links, ok := variant.(schema.SingleNestedAttribute).Attributes["links"]
		if !ok {
			continue
		}
		variantsWithLinks++
		if links.IsComputed() {
			t.Errorf("configuration.%s.links is computed", name)
		}
	}
	if variantsWithLinks == 0 {
		t.Fatal("no configuration type has links")
	}
}

func TestValidateDashboardLink(t *testing.T) {
	ctx := context.Background()
	monitor := func(dashboardID, links string) attr.Value {
		fields := ""
		if dashboardID != "" {
			fields += fmt.Sprintf(`, "dashboardId": %q`, dashboardID)
		}
		configuration := ""
		if links != "" {
			configuration = `, "links": ` + links
		}
		return planJSON(t, fmt.Sprintf(`{"id": "m", "name": "n", "owner": "o", "priority": 1, "permissions": "all"%s,
		  "configuration": {"type": "certificate-expiry", "warnBeforeInDays": 15, "aggregationAlertLogic": "each", "noDataBehavior": "resolve"%s}}`,
			fields, configuration))
	}
	const runbook = `{"type": "url", "label": "Runbook", "url": "https://example.com/runbook"}`
	const dashboard1 = `{"type": "dashboard", "label": "Checkout", "dashboardId": "dash-1"}`
	const dashboard2 = `{"type": "dashboard", "label": "Payments", "dashboardId": "dash-2"}`

	tests := []struct {
		name    string
		monitor attr.Value
		wantErr bool
	}{
		{name: "no links", monitor: monitor("dash-1", "")},
		{name: "no dashboard_id", monitor: monitor("", "["+runbook+"]")},
		{name: "first dashboard link opens the dashboard", monitor: monitor("dash-1", "["+runbook+", "+dashboard1+", "+dashboard2+"]")},
		{name: "another dashboard link comes first", monitor: monitor("dash-1", "["+dashboard2+", "+dashboard1+"]"), wantErr: true},
		{name: "links without the dashboard", monitor: monitor("dash-1", "["+runbook+"]"), wantErr: true},
		{name: "empty links", monitor: withEmptyLinks(t, monitor("dash-1", "")), wantErr: true},
		{name: "links to another dashboard", monitor: monitor("dash-2", "["+dashboard1+"]"), wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if d := validateDashboardLink(ctx, tc.monitor); d.HasError() != tc.wantErr {
				t.Fatalf("errors = %v, want error: %v", d, tc.wantErr)
			}
		})
	}

	t.Run("unknown dashboard_id", func(t *testing.T) {
		unknown := withAttribute(t, monitor("dash-1", "["+runbook+"]"), "dashboard_id", types.StringUnknown())
		if d := validateDashboardLink(ctx, unknown); d.HasError() {
			t.Fatalf("unexpected: %v", d)
		}
	})

	t.Run("unknown dashboard object", func(t *testing.T) {
		withLinks := monitor("dash-1", "["+dashboard1+", "+dashboard2+"]")
		configuration := priorAttributes(ctx, withLinks)["configuration"]
		certificateExpiry := priorAttributes(ctx, configuration)["certificate_expiry"]
		links := priorAttributes(ctx, certificateExpiry)["links"]
		list, d := links.(basetypes.ListValuable).ToListValue(ctx)
		elements := slices.Clone(list.Elements())
		first, d2 := elements[0].(basetypes.ObjectValuable).ToObjectValue(ctx)
		d.Append(d2...)
		dashboardType := first.AttributeTypes(ctx)["dashboard"].(attr.TypeWithAttributeTypes)
		elements[0] = withAttribute(t, elements[0], "dashboard", types.ObjectUnknown(dashboardType.AttributeTypes()))
		unknownList, d3 := links.Type(ctx).(basetypes.ListTypable).ValueFromList(ctx, types.ListValueMust(list.ElementType(ctx), elements))
		if d.Append(d3...); d.HasError() {
			t.Fatal(d)
		}
		unknown := withAttribute(t, withLinks, "configuration",
			withAttribute(t, configuration, "certificate_expiry", withAttribute(t, certificateExpiry, "links", unknownList)))
		if d := validateDashboardLink(ctx, unknown); d.HasError() {
			t.Fatalf("unexpected: %v", d)
		}
	})
}

func TestMonitorFlatten_KeepsConfiguredEmptyFunctions(t *testing.T) {
	ctx := context.Background()
	raw := `{"id": "m", "name": "n", "owner": "o", "priority": 1, "permissions": "all",
	  "configuration": {"type": "log", "conditions": [{"formula": "q1", "operator": "greater_than", "threshold": 1}],
	    "noDataBehavior": "resolve", "timeframe": 5, "aggregationAlertLogic": "each", "groupByFields": [],
	    "queries": [{"filter": "*", "aggregate": {"type": "count"}, "functions": []}]}}`

	// The plan of a configuration with `functions = []` in its query: flattenJSON reads that `[]` as
	// null, so the query's functions are set back to `[]`.
	plan := flattenJSON(t, raw)
	configuration := priorAttributes(ctx, plan)["configuration"]
	log := priorAttributes(ctx, configuration)["log"]
	queries := priorAttributes(ctx, log)["queries"]
	query := withEmptyList(t, priorElements(ctx, queries)[0], "functions")
	queries = withListElement(t, queries, 0, query)
	plan = withAttribute(t, plan, "configuration", withAttribute(t, configuration, "log", withAttribute(t, log, "queries", queries)))

	state := flattenJSONWithPrior(t, raw, plan)
	stateLog := priorAttributes(ctx, priorAttributes(ctx, state)["configuration"])["log"]
	functions := priorAttributes(ctx, priorElements(ctx, priorAttributes(ctx, stateLog)["queries"])[0])["functions"]
	if functions.IsNull() || len(priorElements(ctx, functions)) != 0 {
		t.Fatalf("functions = %v, want [] as planned", functions)
	}
}

func TestMonitorFlatten_EmptyOptionalsAreNull(t *testing.T) {
	state := flattenJSON(t, `{"id": "m", "name": "n", "owner": "o", "message": "", "priority": 1, "permissions": "all",
	  "configuration": {"type": "certificate-expiry", "warnBeforeInDays": 15, "cloudAccounts": [], "aggregationAlertLogic": "each", "noDataBehavior": "resolve"}}`)

	attrs := state.(types.Object).Attributes()
	if !attrs["message"].IsNull() {
		t.Fatalf("message = %v, want null", attrs["message"])
	}
	ctx := context.Background()
	configuration, _ := attrs["configuration"].(basetypes.ObjectValuable).ToObjectValue(ctx)
	certificate, _ := configuration.Attributes()["certificate_expiry"].(basetypes.ObjectValuable).ToObjectValue(ctx)
	if !certificate.Attributes()["cloud_accounts"].IsNull() {
		t.Fatalf("cloud_accounts = %v, want null", certificate.Attributes()["cloud_accounts"])
	}
}

func TestValidateMonitorObjects(t *testing.T) {
	ctx := context.Background()
	config := func(logic string, threshold any, windows, timeframe int) attr.Value {
		raw := map[string]any{
			"id": "m", "name": "n", "owner": "o", "priority": 1.0, "permissions": "all",
			"configuration": map[string]any{
				"type":           "log",
				"conditions":     []any{map[string]any{"formula": "q1", "operator": "greater_than", "threshold": 1.0}},
				"noDataBehavior": "resolve", "timeframe": float64(timeframe), "aggregationAlertLogic": logic,
				"consecutiveWindows": float64(windows), "groupByFields": []any{},
				"queries": []any{map[string]any{"filter": "*", "aggregate": map[string]any{"type": "count"}}},
			},
		}
		if threshold != nil {
			raw["configuration"].(map[string]any)["proportionAlertThreshold"] = threshold
		}
		v, diags := flattenMonitor(ctx, raw, nil)
		if diags.HasError() {
			t.Fatal(diags)
		}
		return v
	}

	if d := validateMonitorObjects(ctx, config("each", nil, 2, 5), ""); d.HasError() {
		t.Fatalf("unexpected: %v", d)
	}
	if d := validateMonitorObjects(ctx, config("proportion", nil, 1, 5), ""); !d.HasError() {
		t.Fatal("proportion without proportion_alert_threshold must fail")
	}
	if d := validateMonitorObjects(ctx, config("proportion", 50.0, 1, 5), ""); d.HasError() {
		t.Fatalf("unexpected: %v", d)
	}
	if d := validateMonitorObjects(ctx, config("each", nil, 10, 1000), ""); !d.HasError() {
		t.Fatal("consecutive_windows x timeframe above 3 days must fail")
	}
	if d := validateMonitorObjects(ctx, config("each", nil, 2, 2160), ""); d.HasError() {
		t.Fatalf("exactly 3 days must pass: %v", d)
	}
	if d := validateMonitorObjects(ctx, config("each", nil, 8, 1<<60), ""); !d.HasError() {
		t.Fatal("overflowing product must fail")
	}
}
