package provider

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"terraform-provider-tsuga/internal/datasource_external_datastore_connection"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestExternalDatastoreConnectionRoundTrip(t *testing.T) {
	for _, connectionParams := range []string{
		`{"type": "postgres", "user": "tsuga", "host": "db.example.com", "port": 5432, "dbName": "app", "sslRequire": true}`,
		`{"type": "my-sql", "user": "tsuga", "host": "db.example.com", "port": 3306, "dbName": "app", "sslRequire": false}`,
		`{"type": "sql-server", "user": "tsuga", "host": "db.example.com", "port": 1433, "dbName": "app"}`,
		`{"type": "databricks", "host": "dbc-1.cloud.databricks.com", "warehouseId": "wh-1", "clientId": "client-1", "catalog": "main"}`,
		`{"type": "big-query", "auth": {"type": "gcp-cluster-identity", "projectId": "project-1"}}`,
		`{"type": "big-query", "auth": {"type": "workload-identity-direct-access", "projectId": "project-1", "workloadIdentityCredentialFile": "{}"}}`,
	} {
		raw := `{"data": {"id": "conn-1", "name": "Warehouse", "clusterId": "cluster-1", "owner": "team-1",
		  "enabledForAggregationWidgets": true, "connectionParams": ` + connectionParams + `}}`

		state, diags := parseExternalDatastoreConnectionResponse(context.Background(), strings.NewReader(raw), nil)
		if diags.HasError() {
			t.Fatalf("unexpected diagnostics: %v", diags)
		}
		got, diags := expandExternalDatastoreConnection(context.Background(), state)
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
}

// The data source holds what the API returns, so an attribute that only the resource has is a secret.
func TestExternalDatastoreConnectionSecretsAreWriteOnly(t *testing.T) {
	ctx := context.Background()
	secrets := map[string]bool{}
	var check func(prefix string, accepted, returned map[string]schema.Attribute)
	check = func(prefix string, accepted, returned map[string]schema.Attribute) {
		for name, attribute := range accepted {
			if _, ok := returned[name]; ok {
				check(prefix+name+".", nestedAttributes(attribute), nestedAttributes(returned[name]))
				continue
			}
			secrets[prefix+name] = true
			if !attribute.IsSensitive() || !attribute.IsWriteOnly() {
				t.Errorf("%s%s is never returned by the API but is not sensitive and write-only", prefix, name)
			}
		}
	}
	check("",
		nestedAttributes(externalDatastoreConnectionSchema(ctx).Attributes["connection_params"]),
		nestedAttributes(datasource_external_datastore_connection.ExternalDatastoreConnectionDataSourceSchema(ctx).Attributes["connection_params"]))

	for _, secret := range []string{"postgres.password", "my_sql.password", "sql_server.password", "databricks.client_secret"} {
		if !secrets[secret] {
			t.Errorf("%s was not checked", secret)
		}
	}
}

func TestExternalDatastoreConnectionKeepsConfiguredEmptyCatalog(t *testing.T) {
	ctx := context.Background()
	raw := `{"data": {"id": "conn-1", "name": "Warehouse", "clusterId": "cluster-1", "owner": "team-1",
	  "enabledForAggregationWidgets": true, "connectionParams": {"type": "databricks",
	  "host": "dbc-1.cloud.databricks.com", "warehouseId": "wh-1", "clientId": "client-1", "catalog": ""}}}`
	catalogPath := path.Root("connection_params").AtName("databricks").AtName("catalog")
	parse := func(prior attr.Value) tfsdk.State {
		value, diags := parseExternalDatastoreConnectionResponse(ctx, strings.NewReader(raw), prior)
		state := tfsdk.State{Schema: externalDatastoreConnectionSchema(ctx)}
		diags.Append(state.Set(ctx, value)...)
		if diags.HasError() {
			t.Fatalf("unexpected diagnostics: %v", diags)
		}
		return state
	}
	catalog := func(state tfsdk.State) types.String {
		var v types.String
		if diags := state.GetAttribute(ctx, catalogPath, &v); diags.HasError() {
			t.Fatalf("unexpected diagnostics: %v", diags)
		}
		return v
	}

	unconfigured := parse(nil)
	if !catalog(unconfigured).IsNull() {
		t.Fatalf("expected an unconfigured empty catalog to be null, got %s", catalog(unconfigured))
	}

	var prior types.Object
	diags := unconfigured.SetAttribute(ctx, catalogPath, "")
	diags.Append(unconfigured.Get(ctx, &prior)...)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	if got := catalog(parse(prior)); !got.Equal(types.StringValue("")) {
		t.Fatalf("expected the configured empty catalog to stay \"\", got %s", got)
	}
}
