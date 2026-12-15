package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"

	"terraform-provider-tsuga/internal/resource_slo"
)

const sloQuery = `{"queries": [{"filter": "status:ok", "aggregate": {"type": "%s", "field": "duration"}, "functions": [{"type": "rate"}, {"type": "time-offset", "seconds": 60}]}], "formula": "q1"}`

func sloJSON(configuration, alerts string) string {
	return fmt.Sprintf(`{"id": "slo-1", "name": "Latency", "description": "", "owner": "team-1", "permissions": "all", "target": 99.9, "timeframeDays": 30,
	  "clusterIds": [], "configuration": %s, "alerts": %s}`, configuration, alerts)
}

func flattenSloJSON(t *testing.T, raw string, ref []any) attr.Value {
	t.Helper()
	var data map[string]any
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		t.Fatal(err)
	}
	v, diags := flattenSlo(context.Background(), data, ref)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	return v
}

func sloRequest(t *testing.T, plan attr.Value, prior []any) (map[string]any, []any) {
	t.Helper()
	body, ref, diags := buildSloRequestBody(context.Background(), plan, prior)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	encoded, _ := json.Marshal(body)
	var out map[string]any
	_ = json.Unmarshal(encoded, &out)
	return out, ref
}

func TestSloRoundTrip(t *testing.T) {
	event := fmt.Sprintf(`{"type": "event", "dataSource": "logs", "goodQuery": %s, "totalQuery": %s, "noDataBehavior": "good",
	  "groupByFields": [{"fields": ["endpoint"], "limit": 10}]}`, fmt.Sprintf(sloQuery, "count"), fmt.Sprintf(sloQuery, "average"))
	timeBased := fmt.Sprintf(`{"type": "time", "dataSource": "metrics", "query": %s, "sliceSizeMinutes": 60,
	  "threshold": {"operator": "less_than", "value": 5.5}, "noDataBehavior": "ignore"}`, fmt.Sprintf(sloQuery, "sum"))
	alerts := `[{"priority": 1, "configuration": {"type": "burn-rate", "burnRate": 14.4}},
	  {"priority": 2, "configuration": {"type": "threshold", "threshold": 99}}]`

	for name, configuration := range map[string]string{"event": event, "time": timeBased} {
		t.Run(name, func(t *testing.T) {
			raw := sloJSON(configuration, alerts)
			var want map[string]any
			_ = json.Unmarshal([]byte(raw), &want)
			delete(want, "id")

			got, _ := sloRequest(t, flattenSloJSON(t, raw, nil), nil)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("round trip mismatch\n got: %#v\nwant: %#v", got, want)
			}
		})
	}
}

func TestSloBuildBodyOmitsUnknownClusterIds(t *testing.T) {
	event := fmt.Sprintf(`{"type": "event", "dataSource": "logs", "goodQuery": %s, "totalQuery": %s, "noDataBehavior": "good"}`,
		fmt.Sprintf(sloQuery, "count"), fmt.Sprintf(sloQuery, "count"))
	plan := flattenSloJSON(t, sloJSON(event, `[]`), nil).(basetypes.ObjectValue)
	attrs := plan.Attributes()
	attrs["cluster_ids"] = types.ListUnknown(types.StringType)
	body, _ := sloRequest(t, basetypes.NewObjectValueMust(plan.AttributeTypes(context.Background()), attrs), nil)
	if _, ok := body["clusterIds"]; ok {
		t.Fatalf("clusterIds should be omitted, got %v", body["clusterIds"])
	}
}

func TestSloUpgradeState(t *testing.T) {
	want := map[string]any{"alerts": []any{
		map[string]any{"priority": 1.0, "configuration": map[string]any{"burn_rate": 14.4}},
		map[string]any{"priority": 2.0, "configuration": map[string]any{"threshold": 99.0}},
	}}
	for name, raw := range map[string]string{
		"v0": `{"alerts": [{"priority": 1, "configuration": {"burn_rate": 14.4}}, {"priority": 2, "configuration": {"threshold": 99}}]}`,
		"v1": `{"alerts": [{"priority": 1, "configuration": {"burn_rate": {"burn_rate": 14.4}}}, {"priority": 2, "configuration": {"threshold": {"threshold": 99}}}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			resp := &resource.UpgradeStateResponse{}
			upgradeSloState(context.Background(), resource.UpgradeStateRequest{RawState: &tfprotov6.RawState{JSON: []byte(raw)}}, resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
			}
			var got map[string]any
			if err := json.Unmarshal(resp.DynamicValue.JSON, &got); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("got %#v, want %#v", got, want)
			}
		})
	}
}

func TestSloRejectsEmptyGroupByFields(t *testing.T) {
	configuration := resource_slo.SloResourceSchema(context.Background()).Attributes["configuration"].(schema.SingleNestedAttribute)
	for _, kind := range []string{"event", "time"} {
		groupBy := configuration.Attributes[kind].(schema.SingleNestedAttribute).Attributes["group_by_fields"].(schema.ListNestedAttribute)
		resp := &validator.ListResponse{}
		for _, v := range groupBy.Validators {
			v.ValidateList(context.Background(), validator.ListRequest{ConfigValue: types.ListValueMust(groupBy.NestedObject.Type(), nil)}, resp)
		}
		if !resp.Diagnostics.HasError() {
			t.Fatalf("%s: empty group_by_fields should be rejected", kind)
		}
	}
}

func TestSloAlertIdentityFollowsContent(t *testing.T) {
	ctx := context.Background()
	configuration := fmt.Sprintf(`{"type": "time", "dataSource": "logs", "query": %s, "sliceSizeMinutes": 60,
	  "threshold": {"operator": "less_than", "value": 1}, "noDataBehavior": "good"}`, fmt.Sprintf(sloQuery, "count"))

	priorState := flattenSloJSON(t, sloJSON(configuration, `[
	  {"id": "a1", "sloId": "slo-1", "priority": 1, "configuration": {"type": "burn-rate", "burnRate": 14}},
	  {"id": "a2", "sloId": "slo-1", "priority": 2, "configuration": {"type": "threshold", "threshold": 99}}]`), nil)
	prior, diags := expandSloAlerts(ctx, priorState.(types.Object).Attributes()["alerts"].(types.List))
	if diags.HasError() {
		t.Fatal(diags)
	}

	// The plan reorders the alerts and adds a new one; none of them has an id yet.
	plan := flattenSloJSON(t, sloJSON(configuration, `[
	  {"priority": 2, "configuration": {"type": "threshold", "threshold": 99}},
	  {"priority": 3, "configuration": {"type": "burn-rate", "burnRate": 6}},
	  {"priority": 1, "configuration": {"type": "burn-rate", "burnRate": 14}}]`), nil)

	body, ref := sloRequest(t, plan, prior)
	var ids []any
	for _, a := range body["alerts"].([]any) {
		ids = append(ids, a.(map[string]any)["id"])
	}
	if want := []any{"a2", nil, "a1"}; !reflect.DeepEqual(ids, want) {
		t.Fatalf("alert ids = %v, want %v", ids, want)
	}

	// The API returns the alerts in another order, with an id for the new one and a field the provider
	// does not know.
	returned := []any{
		map[string]any{"id": "a3", "sloId": "slo-1", "createdAt": "now", "priority": 3.0, "configuration": map[string]any{"type": "burn-rate", "burnRate": 6.0}},
		map[string]any{"id": "a1", "sloId": "slo-1", "createdAt": "now", "priority": 1.0, "configuration": map[string]any{"type": "burn-rate", "burnRate": 14.0}},
		map[string]any{"id": "a2", "sloId": "slo-1", "createdAt": "now", "priority": 2.0, "configuration": map[string]any{"type": "threshold", "threshold": 99.0}},
	}
	var got []string
	for _, a := range orderSloAlerts(returned, ref) {
		got = append(got, a.(map[string]any)["id"].(string))
	}
	if want := []string{"a2", "a3", "a1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("alert order = %v, want %v", got, want)
	}
}

func TestSloAlertConfigurationIsFlat(t *testing.T) {
	configuration := fmt.Sprintf(`{"type": "time", "dataSource": "logs", "query": %s, "sliceSizeMinutes": 60,
	  "threshold": {"operator": "less_than", "value": 1}, "noDataBehavior": "good"}`, fmt.Sprintf(sloQuery, "count"))
	state := flattenSloJSON(t, sloJSON(configuration, `[{"id": "a1", "sloId": "slo-1", "priority": 1, "configuration": {"type": "burn-rate", "burnRate": 14}}]`), nil)

	alerts := state.(types.Object).Attributes()["alerts"].(types.List).Elements()
	attrs := func(v attr.Value) map[string]attr.Value {
		o, _ := v.(basetypes.ObjectValuable).ToObjectValue(context.Background())
		return o.Attributes()
	}
	alertConfiguration := attrs(attrs(alerts[0])["configuration"])
	if got := alertConfiguration["burn_rate"].(types.Float64).ValueFloat64(); got != 14 {
		t.Fatalf("burn_rate = %v, want 14", got)
	}
	if !alertConfiguration["threshold"].IsNull() {
		t.Fatalf("threshold = %v, want null", alertConfiguration["threshold"])
	}
}

func TestSloFlatten_UnknownConfigurationTypeWarns(t *testing.T) {
	var data map[string]any
	_ = json.Unmarshal([]byte(`{"id": "s", "configuration": {"type": "does-not-exist"}}`), &data)
	if _, diags := flattenSlo(context.Background(), data, nil); diags.HasError() || diags.WarningsCount() == 0 {
		t.Fatalf("expected a warning for an unsupported configuration type, got %v", diags)
	}
}
