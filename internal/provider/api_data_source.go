package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/datasourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

var (
	_ datasource.DataSource                     = (*apiDataSource)(nil)
	_ datasource.DataSourceWithConfigure        = (*apiDataSource)(nil)
	_ datasource.DataSourceWithConfigValidators = (*apiDataSource)(nil)

	pathPlaceholder = regexp.MustCompile(`\{([^}]+)\}`)
	upperCase       = regexp.MustCompile(`[A-Z]`)
)

const listPageSize = 1000

// apiDataSource reads one GET endpoint into a generated data source schema. `{name}` in path is
// filled from the camelCase-to-snake_case attribute of the configuration. When the API returns a
// list under `data`, it is stored in the attribute named like the data source and every page is
// read unless the configuration sets `limit` or `offset`. Other configured attributes are sent as
// query parameters. When the schema makes `id` optional (see tools/patch-provider-code-spec.js), the
// object can be selected by its `name` instead.
type apiDataSource struct {
	typeName string
	path     string
	schema   func(context.Context) dsschema.Schema
	client   *TsugaClient
}

func newAPIDataSource(typeName, path string, schema func(context.Context) dsschema.Schema) func() datasource.DataSource {
	return func() datasource.DataSource {
		return &apiDataSource{typeName: typeName, path: path, schema: schema}
	}
}

func (d *apiDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*TsugaClient)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *TsugaClient, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}

	d.client = client
}

func (d *apiDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_" + d.typeName
}

func (d *apiDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = d.schema(ctx)
}

func (d *apiDataSource) looksUpByName(s dsschema.Schema) bool {
	id, ok := s.Attributes["id"]
	return ok && id.IsOptional()
}

func (d *apiDataSource) ConfigValidators(ctx context.Context) []datasource.ConfigValidator {
	if !d.looksUpByName(d.schema(ctx)) {
		return nil
	}
	return []datasource.ConfigValidator{
		datasourcevalidator.ExactlyOneOf(path.MatchRoot("id"), path.MatchRoot("name")),
	}
}

func snakeCase(name string) string {
	return upperCase.ReplaceAllStringFunc(name, func(c string) string { return "_" + string(c[0]+'a'-'A') })
}

func (d *apiDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config types.Object
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	state, diags := d.read(ctx, config)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (d *apiDataSource) read(ctx context.Context, config types.Object) (attr.Value, diag.Diagnostics) {
	var diags diag.Diagnostics
	configured := config.Attributes()
	s := d.schema(ctx)

	if d.looksUpByName(s) && configured["id"].IsNull() {
		id, d2 := d.findIDByName(ctx, configured["name"].(basetypes.StringValue).ValueString())
		diags.Append(d2...)
		if diags.HasError() {
			return nil, diags
		}
		configured["id"] = types.StringValue(id)
		delete(configured, "name")
	}

	apiPath := pathPlaceholder.ReplaceAllStringFunc(d.path, func(m string) string {
		name := snakeCase(m[1 : len(m)-1])
		s, _ := configured[name].(basetypes.StringValuable)
		if s == nil {
			return m
		}
		v, _ := s.ToStringValue(ctx)
		return url.PathEscape(v.ValueString())
	})
	if pathPlaceholder.MatchString(apiPath) {
		diags.AddError("Missing argument", fmt.Sprintf("The data source needs the argument that fills %s.", d.path))
		return nil, diags
	}

	query := url.Values{}
	for name, v := range configured {
		if v.IsNull() || v.IsUnknown() {
			continue
		}
		switch t := v.(type) {
		case basetypes.StringValue:
			query.Set(camelCase(name), t.ValueString())
		case basetypes.Int64Value:
			query.Set(camelCase(name), strconv.FormatInt(t.ValueInt64(), 10))
		case basetypes.BoolValue:
			query.Set(camelCase(name), strconv.FormatBool(t.ValueBool()))
		}
	}
	for _, m := range pathPlaceholder.FindAllStringSubmatch(d.path, -1) {
		query.Del(m[1])
		query.Del(snakeCase(m[1]))
	}

	_, paged := s.Attributes["offset"]
	paged = paged && query.Get("offset") == "" && query.Get("limit") == ""

	var data any
	for offset := 0; ; {
		q := url.Values{}
		for k, v := range query {
			q[k] = v
		}
		if paged {
			q.Set("limit", strconv.Itoa(listPageSize))
			q.Set("offset", strconv.Itoa(offset))
		}
		page, total, d2 := d.get(ctx, apiPath, q)
		diags.Append(d2...)
		if diags.HasError() {
			return nil, diags
		}

		items, isList := page.([]any)
		if !isList || !paged {
			data = page
			break
		}
		all, _ := data.([]any)
		data = append(all, items...)
		offset += len(items)
		if len(items) < listPageSize || (total != nil && offset >= *total) {
			break
		}
	}

	if _, isList := data.([]any); isList {
		data = map[string]any{camelCase(d.typeName): data}
	}
	attrs := resourceAttributes(s.Attributes)
	flat, d2 := flattenAPIValue(ctx, data, s.Type(), attrs, "", false, nil)
	diags.Append(d2...)
	if diags.HasError() {
		return nil, diags
	}

	obj := flat.(basetypes.ObjectValuable)
	value, d2 := obj.ToObjectValue(ctx)
	diags.Append(d2...)
	merged := value.Attributes()
	for name, v := range configured {
		if !v.IsNull() && !v.IsUnknown() && merged[name].IsNull() {
			merged[name] = v
		}
	}
	state, d2 := types.ObjectValue(value.AttributeTypes(ctx), merged)
	diags.Append(d2...)
	return state, diags
}

// findIDByName returns the id of the only object of the list endpoint with this exact name. The list
// is read page by page as long as the API reports more items than were returned.
func (d *apiDataSource) findIDByName(ctx context.Context, name string) (string, diag.Diagnostics) {
	listPath := strings.TrimSuffix(d.path, "/{id}")
	var ids []string
	for offset := 0; ; {
		query := url.Values{}
		if offset > 0 {
			query.Set("offset", strconv.Itoa(offset))
		}
		page, total, diags := d.get(ctx, listPath, query)
		if diags.HasError() {
			return "", diags
		}
		items, _ := page.([]any)
		for _, item := range items {
			object, _ := item.(map[string]any)
			if id, ok := object["id"].(string); ok && object["name"] == name {
				ids = append(ids, id)
			}
		}
		offset += len(items)
		if len(items) == 0 || total == nil || offset >= *total {
			break
		}
	}

	var diags diag.Diagnostics
	switch len(ids) {
	case 0:
		diags.AddAttributeError(path.Root("name"), "Not found", fmt.Sprintf("No %s was found with name %q.", d.typeName, name))
	case 1:
		return ids[0], diags
	default:
		diags.AddAttributeError(path.Root("name"), "Several matches",
			fmt.Sprintf("%d %s objects have the name %q: set `id` instead, to one of %s.", len(ids), d.typeName, name, strings.Join(ids, ", ")))
	}
	return "", diags
}

// get returns the `data` of one response and the total count of the paginated result, if any.
func (d *apiDataSource) get(ctx context.Context, apiPath string, query url.Values) (any, *int, diag.Diagnostics) {
	var diags diag.Diagnostics
	if len(query) > 0 {
		apiPath += "?" + query.Encode()
	}
	httpResp, err := d.client.doRequest(ctx, http.MethodGet, apiPath, nil)
	if err != nil {
		diags.AddError("Client Error", fmt.Sprintf("Unable to read %s: %s", d.typeName, err))
		return nil, nil, diags
	}
	defer func() { _ = httpResp.Body.Close() }()

	if httpResp.StatusCode == http.StatusNotFound {
		diags.AddError("Not found", fmt.Sprintf("%s was not found (%s).", d.typeName, apiPath))
		return nil, nil, diags
	}
	if err := d.client.checkResponse(httpResp); err != nil {
		diags.AddError("API Error", fmt.Sprintf("Unable to read %s: %s", d.typeName, err))
		return nil, nil, diags
	}

	var body struct {
		Data     any `json:"data"`
		Metadata struct {
			Pagination struct {
				TotalCount *int `json:"totalCount"`
			} `json:"pagination"`
		} `json:"metadata"`
	}
	if err := json.NewDecoder(httpResp.Body).Decode(&body); err != nil {
		diags.AddError("Parse Error", fmt.Sprintf("Unable to parse response: %s", err))
		return nil, nil, diags
	}
	return body.Data, body.Metadata.Pagination.TotalCount, diags
}
