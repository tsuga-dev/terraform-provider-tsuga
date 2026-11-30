package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

func flattenJSON(t *testing.T, raw string) attr.Value {
	t.Helper()
	var data map[string]any
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		t.Fatal(err)
	}
	v, diags := flattenMonitor(context.Background(), data)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	return v
}

func requestJSON(t *testing.T, plan attr.Value) map[string]any {
	t.Helper()
	body, diags := buildMonitorRequestBody(context.Background(), plan)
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

func TestMonitorFlatten_UnknownTypeFails(t *testing.T) {
	var data map[string]any
	_ = json.Unmarshal([]byte(`{"id": "m", "configuration": {"type": "does-not-exist"}}`), &data)
	if _, diags := flattenMonitor(context.Background(), data); !diags.HasError() {
		t.Fatal("expected an error for an unsupported configuration type")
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
		v, diags := flattenMonitor(ctx, raw)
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
