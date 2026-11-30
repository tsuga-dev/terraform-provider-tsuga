package provider

import (
	"context"
	"terraform-provider-tsuga/internal/aggregate"
	"terraform-provider-tsuga/internal/resource_slo"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestExpandAggregationFunctions_SupportsLastAndTimeOffset(t *testing.T) {
	functions, diags := types.ListValue(
		types.ObjectType{AttrTypes: resource_slo.AggregationFunctionAttrTypes()},
		[]attr.Value{
			types.ObjectValueMust(resource_slo.AggregationFunctionAttrTypes(), map[string]attr.Value{
				"per_second":  types.ObjectNull(resource_slo.AggregationFunctionEmptyAttrTypes()),
				"per_minute":  types.ObjectNull(resource_slo.AggregationFunctionEmptyAttrTypes()),
				"per_hour":    types.ObjectNull(resource_slo.AggregationFunctionEmptyAttrTypes()),
				"rate":        types.ObjectNull(resource_slo.AggregationFunctionEmptyAttrTypes()),
				"increase":    types.ObjectNull(resource_slo.AggregationFunctionEmptyAttrTypes()),
				"last":        types.ObjectValueMust(resource_slo.AggregationFunctionEmptyAttrTypes(), map[string]attr.Value{}),
				"time_offset": types.ObjectNull(resource_slo.AggregationFunctionTimeOffsetAttrTypes()),
			}),
			types.ObjectValueMust(resource_slo.AggregationFunctionAttrTypes(), map[string]attr.Value{
				"per_second": types.ObjectNull(resource_slo.AggregationFunctionEmptyAttrTypes()),
				"per_minute": types.ObjectNull(resource_slo.AggregationFunctionEmptyAttrTypes()),
				"per_hour":   types.ObjectNull(resource_slo.AggregationFunctionEmptyAttrTypes()),
				"rate":       types.ObjectNull(resource_slo.AggregationFunctionEmptyAttrTypes()),
				"increase":   types.ObjectNull(resource_slo.AggregationFunctionEmptyAttrTypes()),
				"last":       types.ObjectNull(resource_slo.AggregationFunctionEmptyAttrTypes()),
				"time_offset": types.ObjectValueMust(resource_slo.AggregationFunctionTimeOffsetAttrTypes(), map[string]attr.Value{
					"seconds": types.Int64Value(3600),
				}),
			}),
		},
	)
	if diags.HasError() {
		t.Fatalf("failed to build functions list: %v", diags)
	}

	expanded, expandDiags := expandAggregationFunctions(context.Background(), functions)
	if expandDiags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", expandDiags)
	}

	if len(expanded) != 2 {
		t.Fatalf("expected 2 functions, got %d", len(expanded))
	}
	if expanded[0].Type != "last" {
		t.Fatalf("expected first function type to be last, got %q", expanded[0].Type)
	}
	if expanded[1].Type != "time-offset" {
		t.Fatalf("expected second function type to be time-offset, got %q", expanded[1].Type)
	}
	if expanded[1].Seconds == nil || *expanded[1].Seconds != 3600 {
		t.Fatalf("expected second function seconds to be 3600, got %#v", expanded[1].Seconds)
	}
}

func TestFlattenAggregationFunctions_SupportsLastAndTimeOffset(t *testing.T) {
	seconds := int64(1800)
	functions := []monitorAPIFunction{
		{Type: "last"},
		{Type: "time-offset", Seconds: &seconds},
	}

	flattened, diags := flattenAggregationFunctions(functions)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}

	var models []resource_slo.AggregationFunctionModel
	diags.Append(flattened.ElementsAs(context.Background(), &models, false)...)
	if diags.HasError() {
		t.Fatalf("failed to decode flattened functions: %v", diags)
	}

	if len(models) != 2 {
		t.Fatalf("expected 2 function models, got %d", len(models))
	}
	if models[0].Last == nil {
		t.Fatal("expected first function model to have last set")
	}
	if models[1].TimeOffset == nil {
		t.Fatal("expected second function model to have time_offset set")
	}
	if models[1].TimeOffset.Seconds.IsNull() || models[1].TimeOffset.Seconds.ValueInt64() != 1800 {
		t.Fatalf("expected second function time_offset.seconds to be 1800, got %v", models[1].TimeOffset.Seconds)
	}
}

func TestExpandMonitorAggregate_CountForwardsField(t *testing.T) {
	agg := resource_slo.MonitorAggregateModel{
		Count: &aggregate.CountModel{Field: types.StringValue("batch_process_duration_milliseconds")},
	}

	expanded, diags := expandMonitorAggregate(agg)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}

	if expanded["type"] != "count" {
		t.Fatalf("expected aggregate type count, got %v", expanded["type"])
	}
	if expanded["field"] != "batch_process_duration_milliseconds" {
		t.Fatalf("expected count.field to be forwarded to the API, got %#v", expanded["field"])
	}
}

func TestExpandMonitorAggregate_CountWithoutFieldOmitsField(t *testing.T) {
	agg := resource_slo.MonitorAggregateModel{
		Count: &aggregate.CountModel{Field: types.StringNull()},
	}

	expanded, diags := expandMonitorAggregate(agg)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}

	if expanded["type"] != "count" {
		t.Fatalf("expected aggregate type count, got %v", expanded["type"])
	}
	if _, exists := expanded["field"]; exists {
		t.Fatalf("expected count.field to be omitted when unset, got %#v", expanded["field"])
	}
}

func TestFlattenMonitorAggregate_CountFieldRoundTrips(t *testing.T) {
	aggVal, diags := flattenMonitorAggregate(monitorAPIAggregate{Type: "count", Field: "batch_process_duration_milliseconds"})
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}

	countObj := aggVal.(types.Object).Attributes()["count"].(types.Object)
	field := countObj.Attributes()["field"].(types.String)
	if field.IsNull() || field.ValueString() != "batch_process_duration_milliseconds" {
		t.Fatalf("expected count.field to round-trip from the API, got %v", field)
	}
}

func TestFlattenMonitorAggregate_CountWithoutFieldIsNull(t *testing.T) {
	aggVal, diags := flattenMonitorAggregate(monitorAPIAggregate{Type: "count"})
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}

	countObj := aggVal.(types.Object).Attributes()["count"].(types.Object)
	field := countObj.Attributes()["field"].(types.String)
	if !field.IsNull() {
		t.Fatalf("expected count.field to be null when the API omits it, got %v", field)
	}
}
