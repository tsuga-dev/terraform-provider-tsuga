package provider

import (
	"context"
	"fmt"
	"terraform-provider-tsuga/internal/aggregate"
	"terraform-provider-tsuga/internal/groupby"
	"terraform-provider-tsuga/internal/resource_slo"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Query, aggregate, function and group-by expand/flatten shared by the SLO resource: the SLO
// queries keep the shape monitors had before their schema was generated.

type monitorAPIAggregationGroupBy struct {
	Fields          []string `json:"fields"`
	Limit           float64  `json:"limit"`
	SortOrder       string   `json:"sortOrder,omitempty"`
	ReplaceNullWith string   `json:"replaceNullWith,omitempty"`
}

type monitorAPIQuery struct {
	Filter        string               `json:"filter"`
	Aggregate     monitorAPIAggregate  `json:"aggregate"`
	Functions     []monitorAPIFunction `json:"functions,omitempty"`
	TimeAggregate string               `json:"timeAggregate,omitempty"`
}

type monitorAPIAggregate struct {
	Type       string   `json:"type"`
	Field      string   `json:"field,omitempty"`
	Percentile *float64 `json:"percentile,omitempty"`
}

type monitorAPIFunction struct {
	Type    string `json:"type"`
	Seconds *int64 `json:"seconds,omitempty"`
}

func expandAggregationGroupBy(ctx context.Context, groupByList types.List) ([]monitorAPIAggregationGroupBy, diag.Diagnostics) {
	var diags diag.Diagnostics

	if groupByList.IsNull() || groupByList.IsUnknown() {
		return nil, diags
	}

	var groupByModels []groupby.Model
	diags.Append(groupByList.ElementsAs(ctx, &groupByModels, false)...)
	if diags.HasError() {
		return nil, diags
	}

	result := make([]monitorAPIAggregationGroupBy, 0, len(groupByModels))
	for i, groupBy := range groupByModels {
		if groupBy.Limit.IsNull() || groupBy.Limit.IsUnknown() {
			diags.AddError("Invalid group_by_fields", fmt.Sprintf("group_by_fields[%d].limit is required", i))
			continue
		}

		fields, fDiags := expandStringList(ctx, groupBy.Fields)
		diags.Append(fDiags...)
		if diags.HasError() {
			return nil, diags
		}

		if fields == nil {
			diags.AddError("Invalid group_by_fields", fmt.Sprintf("group_by_fields[%d].fields is required", i))
			return nil, diags
		}

		result = append(result, monitorAPIAggregationGroupBy{
			Fields:          fields,
			Limit:           float64(groupBy.Limit.ValueInt64()),
			SortOrder:       groupBy.SortOrder.ValueString(),
			ReplaceNullWith: groupBy.ReplaceNullWith.ValueString(),
		})
	}

	return result, diags
}

func expandAggregationFunctions(ctx context.Context, functions types.List) ([]monitorAPIFunction, diag.Diagnostics) {
	var diags diag.Diagnostics

	if functions.IsNull() || functions.IsUnknown() {
		return nil, diags
	}

	var functionModels []resource_slo.AggregationFunctionModel
	diags.Append(functions.ElementsAs(ctx, &functionModels, false)...)
	if diags.HasError() {
		return nil, diags
	}

	result := make([]monitorAPIFunction, 0, len(functionModels))
	for i, fn := range functionModels {
		setCount := 0
		var apiFn monitorAPIFunction

		if fn.PerSecond != nil {
			setCount++
			apiFn.Type = "per-second"
		}
		if fn.PerMinute != nil {
			setCount++
			apiFn.Type = "per-minute"
		}
		if fn.PerHour != nil {
			setCount++
			apiFn.Type = "per-hour"
		}
		if fn.Rate != nil {
			setCount++
			apiFn.Type = "rate"
		}
		if fn.Increase != nil {
			setCount++
			apiFn.Type = "increase"
		}
		if fn.Last != nil {
			setCount++
			apiFn.Type = "last"
		}
		if fn.TimeOffset != nil {
			setCount++
			if fn.TimeOffset.Seconds.IsNull() || fn.TimeOffset.Seconds.IsUnknown() {
				diags.AddError("Invalid functions", fmt.Sprintf("functions[%d].time_offset.seconds is required", i))
				continue
			}
			seconds := fn.TimeOffset.Seconds.ValueInt64()
			apiFn.Type = "time-offset"
			apiFn.Seconds = &seconds
		}

		if setCount != 1 {
			diags.AddError("Invalid functions", fmt.Sprintf("functions[%d]: exactly one of per_second, per_minute, per_hour, rate, increase, last, or time_offset must be set", i))
			continue
		}

		result = append(result, apiFn)
	}

	return result, diags
}

func expandQueryFields(ctx context.Context, filter types.String, agg resource_slo.MonitorAggregateModel, functions types.List, timeAggregate types.String) (map[string]interface{}, diag.Diagnostics) {
	var diags diag.Diagnostics

	expandedAgg, aggDiags := expandMonitorAggregate(agg)
	diags.Append(aggDiags...)
	if diags.HasError() {
		return nil, diags
	}

	expandedFunctions, fDiags := expandAggregationFunctions(ctx, functions)
	diags.Append(fDiags...)

	query := map[string]interface{}{
		"filter":    filter.ValueString(),
		"aggregate": expandedAgg,
	}

	if len(expandedFunctions) > 0 {
		query["functions"] = expandedFunctions
	}

	if !timeAggregate.IsNull() && !timeAggregate.IsUnknown() {
		query["timeAggregate"] = timeAggregate.ValueString()
	}

	return query, diags
}

func expandMonitorAggregate(agg resource_slo.MonitorAggregateModel) (map[string]interface{}, diag.Diagnostics) {
	var diags diag.Diagnostics

	if agg.Count != nil {
		result := map[string]interface{}{"type": "count"}
		if !agg.Count.Field.IsNull() && !agg.Count.Field.IsUnknown() {
			result["field"] = agg.Count.Field.ValueString()
		}
		return result, diags
	}
	if agg.UniqueCount != nil && !agg.UniqueCount.Field.IsNull() && !agg.UniqueCount.Field.IsUnknown() {
		return map[string]interface{}{
			"type":  "unique-count",
			"field": agg.UniqueCount.Field.ValueString(),
		}, diags
	}
	if agg.Sum != nil && !agg.Sum.Field.IsNull() && !agg.Sum.Field.IsUnknown() {
		return map[string]interface{}{
			"type":  "sum",
			"field": agg.Sum.Field.ValueString(),
		}, diags
	}
	if agg.Average != nil && !agg.Average.Field.IsNull() && !agg.Average.Field.IsUnknown() {
		return map[string]interface{}{
			"type":  "average",
			"field": agg.Average.Field.ValueString(),
		}, diags
	}
	if agg.Min != nil && !agg.Min.Field.IsNull() && !agg.Min.Field.IsUnknown() {
		return map[string]interface{}{
			"type":  "min",
			"field": agg.Min.Field.ValueString(),
		}, diags
	}
	if agg.Max != nil && !agg.Max.Field.IsNull() && !agg.Max.Field.IsUnknown() {
		return map[string]interface{}{
			"type":  "max",
			"field": agg.Max.Field.ValueString(),
		}, diags
	}
	if agg.Percentile != nil && !agg.Percentile.Field.IsNull() && !agg.Percentile.Field.IsUnknown() {
		return map[string]interface{}{
			"type":       "percentile",
			"field":      agg.Percentile.Field.ValueString(),
			"percentile": agg.Percentile.Percentile.ValueFloat64(),
		}, diags
	}

	diags.AddError("Invalid aggregate", "No aggregate type set")
	return nil, diags
}

func flattenAggregationGroupBy(ctx context.Context, groupBy []monitorAPIAggregationGroupBy) (types.List, diag.Diagnostics) {
	elemType := types.ObjectType{AttrTypes: groupby.AttrTypes()}
	var diags diag.Diagnostics

	if len(groupBy) == 0 {
		list, listDiags := types.ListValue(elemType, []attr.Value{})
		diags.Append(listDiags...)
		return list, diags
	}

	values := make([]attr.Value, 0, len(groupBy))
	for _, gb := range groupBy {
		fields, fDiags := types.ListValueFrom(ctx, types.StringType, gb.Fields)
		diags.Append(fDiags...)
		if diags.HasError() {
			return types.ListNull(elemType), diags
		}

		sortOrder := types.StringNull()
		if gb.SortOrder != "" {
			sortOrder = types.StringValue(gb.SortOrder)
		}

		replaceNullWith := types.StringNull()
		if gb.ReplaceNullWith != "" {
			replaceNullWith = types.StringValue(gb.ReplaceNullWith)
		}

		obj := map[string]attr.Value{
			"fields":            fields,
			"limit":             types.Int64Value(int64(gb.Limit)),
			"sort_order":        sortOrder,
			"replace_null_with": replaceNullWith,
		}

		values = append(values, types.ObjectValueMust(groupby.AttrTypes(), obj))
	}

	list, listDiags := types.ListValue(elemType, values)
	diags.Append(listDiags...)
	return list, diags
}

func flattenAggregationFunctions(functions []monitorAPIFunction) (types.List, diag.Diagnostics) {
	elemType := types.ObjectType{AttrTypes: resource_slo.AggregationFunctionAttrTypes()}

	if len(functions) == 0 {
		return types.ListNull(elemType), nil
	}

	values := make([]attr.Value, 0, len(functions))
	for _, fn := range functions {
		perSecond := types.ObjectNull(resource_slo.AggregationFunctionEmptyAttrTypes())
		perMinute := types.ObjectNull(resource_slo.AggregationFunctionEmptyAttrTypes())
		perHour := types.ObjectNull(resource_slo.AggregationFunctionEmptyAttrTypes())
		rate := types.ObjectNull(resource_slo.AggregationFunctionEmptyAttrTypes())
		increase := types.ObjectNull(resource_slo.AggregationFunctionEmptyAttrTypes())
		last := types.ObjectNull(resource_slo.AggregationFunctionEmptyAttrTypes())
		timeOffset := types.ObjectNull(resource_slo.AggregationFunctionTimeOffsetAttrTypes())

		switch fn.Type {
		case "per-second":
			perSecond = types.ObjectValueMust(resource_slo.AggregationFunctionEmptyAttrTypes(), map[string]attr.Value{})
		case "per-minute":
			perMinute = types.ObjectValueMust(resource_slo.AggregationFunctionEmptyAttrTypes(), map[string]attr.Value{})
		case "per-hour":
			perHour = types.ObjectValueMust(resource_slo.AggregationFunctionEmptyAttrTypes(), map[string]attr.Value{})
		case "rate":
			rate = types.ObjectValueMust(resource_slo.AggregationFunctionEmptyAttrTypes(), map[string]attr.Value{})
		case "increase":
			increase = types.ObjectValueMust(resource_slo.AggregationFunctionEmptyAttrTypes(), map[string]attr.Value{})
		case "last":
			last = types.ObjectValueMust(resource_slo.AggregationFunctionEmptyAttrTypes(), map[string]attr.Value{})
		case "time-offset":
			seconds := types.Int64Null()
			if fn.Seconds != nil {
				seconds = types.Int64Value(*fn.Seconds)
			}
			timeOffset = types.ObjectValueMust(resource_slo.AggregationFunctionTimeOffsetAttrTypes(), map[string]attr.Value{
				"seconds": seconds,
			})
		}

		values = append(values, types.ObjectValueMust(resource_slo.AggregationFunctionAttrTypes(), map[string]attr.Value{
			"per_second":  perSecond,
			"per_minute":  perMinute,
			"per_hour":    perHour,
			"rate":        rate,
			"increase":    increase,
			"last":        last,
			"time_offset": timeOffset,
		}))
	}

	return types.ListValue(elemType, values)
}

func flattenQueryFields(q monitorAPIQuery) (map[string]attr.Value, diag.Diagnostics) {
	aggVal, diags := flattenMonitorAggregate(q.Aggregate)
	if diags.HasError() {
		return nil, diags
	}

	functionsVal, funcDiags := flattenAggregationFunctions(q.Functions)
	diags.Append(funcDiags...)
	if diags.HasError() {
		return nil, diags
	}

	return map[string]attr.Value{
		"filter":         types.StringValue(q.Filter),
		"aggregate":      aggVal,
		"functions":      functionsVal,
		"time_aggregate": stringValueOrNull(q.TimeAggregate),
	}, diags
}

func flattenMonitorAggregate(agg monitorAPIAggregate) (attr.Value, diag.Diagnostics) {
	var diags diag.Diagnostics

	nullField := types.ObjectNull(aggregate.FieldAttrTypes())
	nullPercentile := types.ObjectNull(aggregate.PercentileAttrTypes())
	nullCount := types.ObjectNull(aggregate.CountAttrTypes())

	vals := map[string]attr.Value{
		"count":        nullCount,
		"average":      nullField,
		"max":          nullField,
		"min":          nullField,
		"sum":          nullField,
		"percentile":   nullPercentile,
		"unique_count": nullField,
	}

	switch agg.Type {
	case "count":
		countField := types.StringNull()
		if agg.Field != "" {
			countField = types.StringValue(agg.Field)
		}
		vals["count"] = types.ObjectValueMust(aggregate.CountAttrTypes(), map[string]attr.Value{
			"field": countField,
		})
	case "unique-count":
		vals["unique_count"] = types.ObjectValueMust(aggregate.FieldAttrTypes(), map[string]attr.Value{
			"field": types.StringValue(agg.Field),
		})
	case "sum", "average", "min", "max":
		key := agg.Type
		vals[key] = types.ObjectValueMust(aggregate.FieldAttrTypes(), map[string]attr.Value{
			"field": types.StringValue(agg.Field),
		})
	case "percentile":
		percentile := types.Float64Null()
		if agg.Percentile != nil {
			percentile = types.Float64Value(*agg.Percentile)
		}
		vals["percentile"] = types.ObjectValueMust(aggregate.PercentileAttrTypes(), map[string]attr.Value{
			"field":      types.StringValue(agg.Field),
			"percentile": percentile,
		})
	default:
		diags.AddWarning("Unknown aggregate type", fmt.Sprintf("Unrecognized aggregate type: %s", agg.Type))
	}

	return types.ObjectValueMust(aggregate.AttrTypes(), vals), diags
}
