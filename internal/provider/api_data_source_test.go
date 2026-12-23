package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"terraform-provider-tsuga/internal/datasource_custom_role"
	"terraform-provider-tsuga/internal/datasource_notification_rule"
	"terraform-provider-tsuga/internal/datasource_notification_silence"
	"terraform-provider-tsuga/internal/datasource_operation_api_key"
	"terraform-provider-tsuga/internal/datasource_saml_config"
	"terraform-provider-tsuga/internal/datasource_service"
	"terraform-provider-tsuga/internal/datasource_teams"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

func apiDataSourceConfig(t *testing.T, d *apiDataSource, set map[string]attr.Value) types.Object {
	t.Helper()
	ctx := context.Background()
	attrTypes := d.schema(ctx).Type().(basetypes.ObjectType).AttrTypes
	attrs := map[string]attr.Value{}
	for name, typ := range attrTypes {
		attrs[name] = nullOf(ctx, typ)
	}
	for name, v := range set {
		attrs[name] = v
	}
	config, diags := types.ObjectValue(attrTypes, attrs)
	if diags.HasError() {
		t.Fatal(diags)
	}
	return config
}

func readAPIDataSource(t *testing.T, d *apiDataSource, set map[string]attr.Value) map[string]attr.Value {
	t.Helper()
	state, diags := d.read(context.Background(), apiDataSourceConfig(t, d, set))
	if diags.HasError() {
		t.Fatal(diags)
	}
	return state.(basetypes.ObjectValue).Attributes()
}

func TestAPIDataSourceReadsObjectByPathArgument(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/services/svc-1" || r.URL.RawQuery != "" {
			t.Errorf("unexpected request %s", r.URL)
		}
		_, _ = w.Write([]byte(`{"data": {"id": "svc-1", "serviceName": "api", "traceErrorRate": 0.5}}`))
	}))
	defer srv.Close()

	d := &apiDataSource{
		typeName: "service", path: "/v1/services/{serviceId}", schema: datasource_service.ServiceDataSourceSchema,
		client: &TsugaClient{BaseURL: srv.URL},
	}
	got := readAPIDataSource(t, d, map[string]attr.Value{"service_id": types.StringValue("svc-1")})

	if got["service_id"].(types.String).ValueString() != "svc-1" || got["id"].(types.String).ValueString() != "svc-1" ||
		got["service_name"].(types.String).ValueString() != "api" {
		t.Fatalf("unexpected state %v", got)
	}
}

func TestAPIDataSourceReadsEveryPageOfList(t *testing.T) {
	var offsets []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		offsets = append(offsets, q.Get("offset"))
		if q.Get("name") != "ops" {
			t.Errorf("filter not forwarded: %s", r.URL)
		}
		items := make([]string, listPageSize)
		for i := range items {
			items[i] = `{"id": "t", "name": "ops", "visibility": "public", "tags": []}`
		}
		if q.Get("offset") != "0" {
			items = items[:1]
		}
		_, _ = w.Write([]byte(`{"data": [` + strings.Join(items, ",") + `]}`))
	}))
	defer srv.Close()

	d := &apiDataSource{
		typeName: "teams", path: "/v1/teams", schema: datasource_teams.TeamsDataSourceSchema,
		client: &TsugaClient{BaseURL: srv.URL},
	}
	got := readAPIDataSource(t, d, map[string]attr.Value{"name": types.StringValue("ops")})

	if n := len(got["teams"].(types.List).Elements()); n != listPageSize+1 {
		t.Fatalf("got %d teams, want %d", n, listPageSize+1)
	}
	if len(offsets) != 2 || offsets[0] != "0" || offsets[1] != strconv.Itoa(listPageSize) {
		t.Fatalf("pages requested at offsets %v, want [0 %d]", offsets, listPageSize)
	}
	if got["name"].(types.String).ValueString() != "ops" {
		t.Fatalf("configured name lost: %v", got["name"])
	}
}

func readDataSourceJSON(t *testing.T, typeName, path string, schema func(context.Context) dsschema.Schema, data string, set map[string]attr.Value) map[string]attr.Value {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data": ` + data + `}`))
	}))
	defer srv.Close()
	d := &apiDataSource{typeName: typeName, path: path, schema: schema, client: &TsugaClient{BaseURL: srv.URL}}
	return readAPIDataSource(t, d, set)
}

// dig follows list indexes (int) and object attributes or map keys (string) from v.
func dig(t *testing.T, v attr.Value, keys ...any) attr.Value {
	t.Helper()
	ctx := context.Background()
	for _, key := range keys {
		switch k := key.(type) {
		case int:
			l, ok := v.(basetypes.ListValuable)
			if !ok {
				t.Fatalf("%v is not a list", v)
			}
			lv, _ := l.ToListValue(ctx)
			if k >= len(lv.Elements()) {
				t.Fatalf("%v has no element %d", v, k)
			}
			v = lv.Elements()[k]
		case string:
			switch c := v.(type) {
			case basetypes.ObjectValuable:
				o, _ := c.ToObjectValue(ctx)
				v = o.Attributes()[k]
			case basetypes.MapValuable:
				m, _ := c.ToMapValue(ctx)
				v = m.Elements()[k]
			default:
				t.Fatalf("%v is not an object or map", v)
			}
		}
		if v == nil {
			t.Fatalf("missing %v", key)
		}
	}
	return v
}

func digString(t *testing.T, v attr.Value, keys ...any) string {
	t.Helper()
	s, _ := dig(t, v, keys...).(basetypes.StringValuable).ToStringValue(context.Background())
	return s.ValueString()
}

func TestAPIDataSourceReadsRoleAssetsAndKeyPermissionsAsMaps(t *testing.T) {
	id := map[string]attr.Value{"id": types.StringValue("x")}

	role := readDataSourceJSON(t, "custom_role", "/v1/custom-roles/{id}", datasource_custom_role.CustomRoleDataSourceSchema,
		`{"id": "x", "name": "r", "teamScope": {"type": "all"}, "assets": {"dashboard-folder": "read", "dashboard": "write"}}`, id)
	if got := digString(t, role["assets"], "dashboard-folder"); got != "read" {
		t.Fatalf("assets[dashboard-folder] = %q", got)
	}

	key := readDataSourceJSON(t, "operation_api_key", "/v1/operation-api-keys/{id}", datasource_operation_api_key.OperationApiKeyDataSourceSchema,
		`{"id": "x", "name": "k", "owner": "t", "scope": "owning-team-only", "permissions": {"dashboard-folder": "write"}}`, id)
	if got := digString(t, key["permissions"], "dashboard-folder"); got != "write" {
		t.Fatalf("permissions[dashboard-folder] = %q", got)
	}
}

// The API adds and drops resource types: a role must stay readable by any provider version.
func TestAPIDataSourceReadsRoleWithResourceTypesUnknownToTheProvider(t *testing.T) {
	role := readDataSourceJSON(t, "custom_role", "/v1/custom-roles/{id}", datasource_custom_role.CustomRoleDataSourceSchema,
		`{"id": "x", "name": "r", "teamScope": {"type": "all"}, "assets": {"team": "read", "not-yet-released": "write"}, "telemetry": ["not-yet-released"]}`,
		map[string]attr.Value{"id": types.StringValue("x")})
	if got := digString(t, role["assets"], "not-yet-released"); got != "write" {
		t.Fatalf("assets[not-yet-released] = %q", got)
	}
	if n := len(role["assets"].(types.Map).Elements()); n != 2 {
		t.Fatalf("got %d assets, want the 2 the API returned", n)
	}
}

func TestAPIDataSourceLooksUpByName(t *testing.T) {
	// The first page has 100 items (the API default) and none is a match of "platform", "Platform" included.
	roles := []string{`{"id": "role-case", "name": "Platform"}`, `{"id": "role-dup-1", "name": "dup"}`}
	for len(roles) < 100 {
		roles = append(roles, `{"id": "role-other", "name": "platform-on-call"}`)
	}
	roles = append(roles, `{"id": "role-1", "name": "platform"}`, `{"id": "role-dup-2", "name": "dup"}`)

	for name, tc := range map[string]struct{ id, err string }{
		"platform": {id: "role-1"},
		"plat":     {err: `No custom_role was found with name "plat".`},
		"dup":      {err: "2 custom_role objects have the name \"dup\": set `id` instead, to one of role-dup-1, role-dup-2."},
	} {
		t.Run(name, func(t *testing.T) {
			var requests []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests = append(requests, r.URL.String())
				if r.URL.Path != "/v1/custom-roles" {
					_, _ = w.Write([]byte(`{"data": {"id": "role-1", "name": "platform", "description": "read by id"}}`))
					return
				}
				offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
				page := roles[offset:min(offset+100, len(roles))]
				_, _ = w.Write([]byte(`{"data": [` + strings.Join(page, ",") + `], "metadata": {"pagination": {"totalCount": ` + strconv.Itoa(len(roles)) + `}}}`))
			}))
			defer srv.Close()

			d := &apiDataSource{
				typeName: "custom_role", path: "/v1/custom-roles/{id}", schema: datasource_custom_role.CustomRoleDataSourceSchema,
				client: &TsugaClient{BaseURL: srv.URL},
			}
			state, diags := d.read(context.Background(), apiDataSourceConfig(t, d, map[string]attr.Value{"name": types.StringValue(name)}))

			want := []string{"/v1/custom-roles", "/v1/custom-roles?offset=100"}
			if tc.err != "" {
				if len(diags) != 1 || diags[0].Detail() != tc.err {
					t.Fatalf("diagnostics %v, want %q", diags, tc.err)
				}
			} else {
				if diags.HasError() {
					t.Fatal(diags)
				}
				got := state.(basetypes.ObjectValue).Attributes()
				if digString(t, got["id"]) != tc.id || digString(t, got["name"]) != name || digString(t, got["description"]) != "read by id" {
					t.Fatalf("unexpected state %v", got)
				}
				want = append(want, "/v1/custom-roles/"+tc.id)
			}
			if !slices.Equal(requests, want) {
				t.Fatalf("requests %v, want %v", requests, want)
			}
		})
	}
}

func TestAPIDataSourceReadsSamlConfig(t *testing.T) {
	got := readDataSourceJSON(t, "saml_config", "/v1/saml-configs/{id}", datasource_saml_config.SamlConfigDataSourceSchema,
		`{"id": "x", "provider": "okta", "domains": ["example.com"], "jitConfig": {"type": "enabled",
		  "globalRoleAssignment": {"defaultRole": {"type": "custom", "customRoleId": "role-1"}}}}`,
		map[string]attr.Value{"id": types.StringValue("x")})

	if p := digString(t, got["identity_provider"]); p != "okta" {
		t.Fatalf("identity_provider = %q", p)
	}
	if id := digString(t, got["jit_config"], "enabled", "global_role_assignment", "default_role", "custom_role_id"); id != "role-1" {
		t.Fatalf("custom_role_id = %q", id)
	}
}

func TestAPIDataSourceReadsNotificationRuleConfig(t *testing.T) {
	got := readDataSourceJSON(t, "notification_rule", "/v1/notification-rules/{id}", datasource_notification_rule.NotificationRuleDataSourceSchema,
		`{"id": "x", "name": "n", "targets": [{"id": "t", "config": {"type": "email", "addresses": ["a@example.com"],
		  "renotifyConfig": {"mode": "each", "renotificationStates": ["alert"], "renotifyIntervalMinutes": 30}}}]}`,
		map[string]attr.Value{"id": types.StringValue("x")})

	if a := digString(t, got["targets"], 0, "config", "email", "addresses", 0); a != "a@example.com" {
		t.Fatalf("email address = %q", a)
	}
	if !dig(t, got["targets"], 0, "config", "slack").IsNull() {
		t.Fatal("unselected slack block is set")
	}
	if m := digString(t, got["targets"], 0, "config", "email", "renotify", "mode"); m != "each" {
		t.Fatalf("renotify mode = %q", m)
	}
}

func TestAPIDataSourceReadsNotificationSilenceSchedules(t *testing.T) {
	set := map[string]attr.Value{"id": types.StringValue("x")}
	read := func(schedule string) map[string]attr.Value {
		return readDataSourceJSON(t, "notification_silence", "/v1/notification-silences/{id}", datasource_notification_silence.NotificationSilenceDataSourceSchema,
			`{"id": "x", "name": "n", "schedule": `+schedule+`}`, set)
	}

	oneTime := read(`{"type": "one-time", "startTime": "2026-09-06T12:00:00", "endTime": "2026-09-06T13:00:00"}`)
	if s := digString(t, oneTime["schedule"], "one_time", "start_time"); s != "2026-09-06T12:00:00" {
		t.Fatalf("start_time = %q", s)
	}
	if !dig(t, oneTime["schedule"], "recurring").IsNull() {
		t.Fatal("recurring block is set for a one-time schedule")
	}

	recurring := read(`{"type": "recurring", "timeZone": "UTC", "weeklySchedule": {"monday": [{"startTime": "09:00", "endTime": "10:00"}]}}`)
	if e := digString(t, recurring["schedule"], "recurring", "weekly_schedule", "monday", 0, "end_time"); e != "10:00" {
		t.Fatalf("monday end_time = %q", e)
	}
	if !dig(t, recurring["schedule"], "one_time").IsNull() {
		t.Fatal("one_time block is set for a recurring schedule")
	}
}

func TestAPIDataSourceReadsFixturesWithoutNullFields(t *testing.T) {
	data, err := os.ReadFile("testdata/terraform-export/fixtures.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixtures []terraformExportFixture
	if err := json.Unmarshal(data, &fixtures); err != nil {
		t.Fatal(err)
	}
	byName := map[string]*apiDataSource{}
	for _, newDataSource := range generatedDataSources() {
		d := newDataSource().(*apiDataSource)
		byName[d.typeName] = d
	}

	for _, fixture := range fixtures {
		d := byName[strings.TrimPrefix(fixture.ResourceType, "tsuga_")]
		if d == nil || !strings.Contains(d.path, "{id}") {
			continue
		}
		t.Run(fixture.Name, func(t *testing.T) {
			var input map[string]json.RawMessage
			if err := json.Unmarshal(fixture.Resource, &input); err != nil {
				t.Fatal(err)
			}
			var id string
			if err := json.Unmarshal(input["id"], &id); err != nil {
				t.Fatal(err)
			}
			got := readDataSourceJSON(t, d.typeName, d.path, d.schema, string(fixture.Resource), map[string]attr.Value{"id": types.StringValue(id)})
			for key, raw := range input {
				if v, ok := got[snakeCase(key)]; ok && string(raw) != "null" && v.IsNull() {
					t.Errorf("%s is null, the API returned %s", key, raw)
				}
			}
		})
	}
}

func TestGeneratedDataSourceSchemasAreValid(t *testing.T) {
	ctx := context.Background()
	for _, newDataSource := range generatedDataSources() {
		d := newDataSource()
		var resp datasource.SchemaResponse
		d.Schema(ctx, datasource.SchemaRequest{}, &resp)
		if diags := resp.Schema.ValidateImplementation(ctx); diags.HasError() {
			t.Errorf("%T: %v", d, diags)
		}
	}
}
