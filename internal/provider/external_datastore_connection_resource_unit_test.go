package provider

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestExternalDatastoreConnectionRoundTrip(t *testing.T) {
	for _, connectionParams := range []string{
		`{"type": "postgres", "user": "tsuga", "host": "db.example.com", "port": 5432, "dbName": "app", "sslRequire": true}`,
		`{"type": "my-sql", "user": "tsuga", "host": "db.example.com", "port": 3306, "dbName": "app", "sslRequire": false}`,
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

func TestExternalDatastoreConnectionSecretsAreWriteOnly(t *testing.T) {
	s := externalDatastoreConnectionSchema(context.Background())
	params := nestedAttributes(s.Attributes["connection_params"])
	for _, secret := range [][2]string{{"postgres", "password"}, {"my_sql", "password"}, {"databricks", "client_secret"}} {
		if !nestedAttributes(params[secret[0]])[secret[1]].IsWriteOnly() {
			t.Errorf("%s.%s is not write-only", secret[0], secret[1])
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
