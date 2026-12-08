package provider

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"terraform-provider-tsuga/internal/resource_route"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

const routeProcessors = `[
  {"id": "m", "type": "mapper", "tags": [], "params": {"subtype": "map-attributes", "attributes": [{"originAttribute": "msg", "targetAttribute": "message", "keepOrigin": false, "overrideTarget": true}]}},
  {"id": "g", "type": "parse-attribute", "tags": [], "params": {"subtype": "grok", "attributeName": "message", "rules": ["%{GREEDYDATA:rest}"], "samples": []}},
  {"id": "c", "type": "creator", "tags": [], "params": {"subtype": "category", "targetAttribute": "severity", "clauses": [{"query": "a", "value": "b"}]}},
  {"id": "s", "type": "split", "tags": [], "params": {"items": [
    {"query": "x", "processors": [{"id": "l", "type": "mapper", "tags": [], "params": {"subtype": "map-level", "attributeName": "severity"}}]},
    {"query": "", "processors": []}]}}
]`

const metricRouteProcessors = `[
  {"id": "m", "type": "mapper", "tags": [], "params": {"subtype": "map-attributes", "attributes": [{"originAttribute": "svc", "targetAttribute": "service.name", "keepOrigin": false, "overrideTarget": true}]}},
  {"id": "g", "type": "parse-attribute", "tags": [], "params": {"subtype": "grok", "attributeName": "metric.name", "rules": ["%{WORD:ns}"], "samples": []}},
  {"id": "c", "type": "creator", "tags": [], "params": {"subtype": "format-string", "targetAttribute": "unit", "formatString": "{{ns}}", "overrideTarget": true, "replaceMissingByEmpty": false}}
]`

var spanRouteProcessors = strings.Replace(routeProcessors, `"subtype": "map-level", "attributeName": "severity"`, `"subtype": "map-attributes", "attributes": [{"originAttribute": "a", "targetAttribute": "b", "keepOrigin": false, "overrideTarget": true}]`, 1)

func routeJSON(extra, processors string) string {
	return `{"data": {"id": "r-1", "name": "n", "owner": "team-1", "isEnabled": true, "tags": [], ` + extra + `, "processors": ` + processors + `}}`
}

func assertRouteRoundTrip(t *testing.T, raw string, parse func(string) (attr.Value, diag.Diagnostics)) {
	t.Helper()
	state, diags := parse(raw)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	got, diags := expandAPIObject(context.Background(), state)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}

	var want struct{ Data map[string]any }
	_ = json.Unmarshal([]byte(raw), &want)
	delete(want.Data, "id")
	encoded, _ := json.Marshal(got)
	var normalized map[string]any
	_ = json.Unmarshal(encoded, &normalized)
	if !reflect.DeepEqual(normalized, want.Data) {
		t.Fatalf("round trip mismatch\n got: %#v\nwant: %#v", normalized, want.Data)
	}
}

func TestRouteRoundTrip(t *testing.T) {
	assertRouteRoundTrip(t, routeJSON(`"query": "level:ERROR"`, routeProcessors), func(raw string) (attr.Value, diag.Diagnostics) {
		return parseRouteResponse(context.Background(), strings.NewReader(raw))
	})
}

func TestMetricRouteRoundTrip(t *testing.T) {
	assertRouteRoundTrip(t, routeJSON(`"metricNameRegex": "^a$"`, metricRouteProcessors), func(raw string) (attr.Value, diag.Diagnostics) {
		return parseMetricRouteResponse(context.Background(), strings.NewReader(raw))
	})
}

func TestSpanAndRumRouteRoundTrip(t *testing.T) {
	assertRouteRoundTrip(t, routeJSON(`"query": "*"`, spanRouteProcessors), func(raw string) (attr.Value, diag.Diagnostics) {
		return parseSpanRouteResponse(context.Background(), strings.NewReader(raw))
	})
	assertRouteRoundTrip(t, routeJSON(`"query": "*"`, spanRouteProcessors), func(raw string) (attr.Value, diag.Diagnostics) {
		return parseRumRouteResponse(context.Background(), strings.NewReader(raw))
	})
}

func TestRouteProcessorsKeepVariantObjects(t *testing.T) {
	state, diags := parseRouteResponse(context.Background(), strings.NewReader(routeJSON(`"query": "*"`, routeProcessors)))
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}

	processors := state.(types.Object).Attributes()["processors"].(types.List).Elements()
	set := func(v attr.Value) []string {
		var names []string
		o, _ := v.(basetypes.ObjectValuable).ToObjectValue(context.Background())
		for name, a := range o.Attributes() {
			if !a.IsNull() {
				names = append(names, name)
			}
		}
		return names
	}
	for i, want := range []string{"mapper", "parse_attribute", "creator", "split"} {
		if got := set(processors[i]); !reflect.DeepEqual(got, []string{want}) {
			t.Fatalf("processors[%d] sets %v, want only %s", i, got, want)
		}
	}
}

func TestRouteSchemaNestsSplitFourDeep(t *testing.T) {
	depth := 0
	for attrs := resource_route.RouteResourceSchema(context.Background()).Attributes; ; depth++ {
		split, ok := nestedAttributes(attrs["processors"])["split"]
		if !ok {
			break
		}
		attrs = nestedAttributes(nestedAttributes(nestedAttributes(split)["params"])["items"])
	}
	if depth != 4 {
		t.Fatalf("split processors nest %d deep, want 4", depth)
	}
}
