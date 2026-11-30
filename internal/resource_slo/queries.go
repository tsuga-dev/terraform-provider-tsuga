package resource_slo

import (
	"terraform-provider-tsuga/internal/aggregate"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// QueriesSchema returns the schema for the aggregation-query list
// (filter + aggregate + functions), the monitor query shape SLOs reuse for
// their good/total/query formulas, without fill (the API derives it from the
// SLO type). It is hand-written, not generated.
func QueriesSchema() schema.Attribute {
	return schema.ListNestedAttribute{
		Required: true,
		Validators: []validator.List{
			listvalidator.SizeAtMost(15),
		},
		NestedObject: schema.NestedAttributeObject{
			Attributes: map[string]schema.Attribute{
				"filter": schema.StringAttribute{
					Required: true,
					Validators: []validator.String{
						stringvalidator.LengthAtMost(10000),
					},
				},
				"aggregate": aggregate.Schema(),
				"functions": aggregationFunctionsSchema(),
				"time_aggregate": schema.StringAttribute{
					Optional:    true,
					Description: "Per-series rollup applied within each time bucket before the cross-series aggregate. When omitted, a default is derived from the metric type.",
					Validators: []validator.String{
						stringvalidator.OneOf("avg", "sum", "min", "max", "last"),
					},
				},
			},
		},
	}
}

func aggregationFunctionsSchema() schema.Attribute {
	return schema.ListNestedAttribute{
		Optional: true,
		Validators: []validator.List{
			listvalidator.SizeAtMost(10),
		},
		NestedObject: schema.NestedAttributeObject{
			Attributes: map[string]schema.Attribute{
				"per_second":  aggregationFunctionEmptySchema(),
				"per_minute":  aggregationFunctionEmptySchema(),
				"per_hour":    aggregationFunctionEmptySchema(),
				"rate":        aggregationFunctionEmptySchema(),
				"increase":    aggregationFunctionEmptySchema(),
				"last":        aggregationFunctionEmptySchema(),
				"time_offset": aggregationFunctionTimeOffsetSchema(),
			},
		},
	}
}

func aggregationFunctionEmptySchema() schema.Attribute {
	return schema.SingleNestedAttribute{
		Optional:   true,
		Attributes: map[string]schema.Attribute{},
	}
}

func aggregationFunctionTimeOffsetSchema() schema.Attribute {
	return schema.SingleNestedAttribute{
		Optional: true,
		Attributes: map[string]schema.Attribute{
			"seconds": schema.Int64Attribute{
				Required: true,
				Validators: []validator.Int64{
					int64validator.AtLeast(1),
				},
			},
		},
	}
}

type MonitorAggregateModel struct {
	Count       *aggregate.CountModel      `tfsdk:"count"`
	Average     *aggregate.FieldModel      `tfsdk:"average"`
	Max         *aggregate.FieldModel      `tfsdk:"max"`
	Min         *aggregate.FieldModel      `tfsdk:"min"`
	Sum         *aggregate.FieldModel      `tfsdk:"sum"`
	Percentile  *aggregate.PercentileModel `tfsdk:"percentile"`
	UniqueCount *aggregate.FieldModel      `tfsdk:"unique_count"`
}

type AggregationFunctionModel struct {
	PerSecond  *AggregationFunctionEmptyModel      `tfsdk:"per_second"`
	PerMinute  *AggregationFunctionEmptyModel      `tfsdk:"per_minute"`
	PerHour    *AggregationFunctionEmptyModel      `tfsdk:"per_hour"`
	Rate       *AggregationFunctionEmptyModel      `tfsdk:"rate"`
	Increase   *AggregationFunctionEmptyModel      `tfsdk:"increase"`
	Last       *AggregationFunctionEmptyModel      `tfsdk:"last"`
	TimeOffset *AggregationFunctionTimeOffsetModel `tfsdk:"time_offset"`
}

type AggregationFunctionEmptyModel struct{}

type AggregationFunctionTimeOffsetModel struct {
	Seconds types.Int64 `tfsdk:"seconds"`
}

func QueryAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"filter":         types.StringType,
		"aggregate":      types.ObjectType{AttrTypes: aggregate.AttrTypes()},
		"functions":      types.ListType{ElemType: types.ObjectType{AttrTypes: AggregationFunctionAttrTypes()}},
		"time_aggregate": types.StringType,
	}
}

func AggregationFunctionAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"per_second":  types.ObjectType{AttrTypes: AggregationFunctionEmptyAttrTypes()},
		"per_minute":  types.ObjectType{AttrTypes: AggregationFunctionEmptyAttrTypes()},
		"per_hour":    types.ObjectType{AttrTypes: AggregationFunctionEmptyAttrTypes()},
		"rate":        types.ObjectType{AttrTypes: AggregationFunctionEmptyAttrTypes()},
		"increase":    types.ObjectType{AttrTypes: AggregationFunctionEmptyAttrTypes()},
		"last":        types.ObjectType{AttrTypes: AggregationFunctionEmptyAttrTypes()},
		"time_offset": types.ObjectType{AttrTypes: AggregationFunctionTimeOffsetAttrTypes()},
	}
}

func AggregationFunctionEmptyAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{}
}

func AggregationFunctionTimeOffsetAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"seconds": types.Int64Type,
	}
}
