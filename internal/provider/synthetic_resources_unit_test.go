package provider

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func generatedResource(t *testing.T, name string, baseURL string) *crudResource {
	t.Helper()
	for _, factory := range generatedResources() {
		if r := factory().(*crudResource); r.d.Name == name {
			r.client = &TsugaClient{BaseURL: baseURL, Token: "t"}
			return r
		}
	}
	t.Fatalf("%s is not a generated resource", name)
	return nil
}

const syntheticTestJSON = `{"data": {
  "id": "test-1", "name": "Checkout", "owner": "team-1", "type": "api",
  "tags": [{"key": "env", "value": "prod"}],
  "locations": ["aws:us-east-1", "aws:eu-central-1"],
  "scheduling": {"type": "interval", "interval": "5m"},
  "retry": {"count": 1, "intervalMs": 500},
  "alert": {"priority": 2, "minNumberOfFailingLocations": 1, "numberOfConsecutiveFailures": 3, "message": "Checkout is down"},
  "variables": [
    {"type": "local", "name": "USER_NAME", "isSecret": false, "value": "synthetic"},
    {"type": "local", "name": "PASSWORD", "isSecret": true},
    {"type": "global", "name": "TOKEN", "refId": "variable-1"}
  ],
  "steps": [
    {"type": "http", "id": "login", "name": "Log in", "timeoutMs": 5000,
      "definition": {"method": "POST", "endpoint": "https://example.com/login",
        "headers": {"Accept": {"value": "application/json"}}, "cookie": {},
        "auth": {"type": "oauth2-client-credentials", "tokenUrl": "https://example.com/token", "clientId": "client", "clientSecret": "{{ TOKEN }}"},
        "body": {"type": "json", "value": "{}"}},
      "retry": {"count": 2, "intervalMs": 100},
      "assertions": [{"id": "status", "source": "status_code", "operator": "equal", "target": "200"}],
      "outputs": [
        {"name": "SESSION", "source": "body", "parser": {"type": "json_path", "value": "$.session"}},
        {"name": "REQUEST_ID", "source": "header", "property": "x-request-id", "parser": {"type": "raw"}},
        {"name": "DURATION", "source": "response_time"}
      ]},
    {"type": "http", "id": "cart", "timeoutMs": 1000,
      "definition": {"method": "GET", "endpoint": "https://example.com/cart", "headers": {}, "cookie": {"session": {"value": "{{ SESSION }}"}},
        "auth": {"type": "api-key", "key": "x-api-key", "value": "{{ TOKEN }}"}},
      "assertions": [], "outputs": []}
  ],
  "monitorStatus": "ok", "createdAt": "2026-12-23T10:00:00.000Z", "updatedAt": "2026-12-23T10:00:00.000Z"
}}`

func TestSyntheticTestRoundTrip(t *testing.T) {
	ctx := context.Background()
	r := generatedResource(t, "synthetic_test", "")

	state, diags := r.parse(ctx, strings.NewReader(syntheticTestJSON), types.ObjectNull(nil))
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	body, diags := expandAPIObject(ctx, state)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}

	var want struct{ Data map[string]any }
	_ = json.Unmarshal([]byte(syntheticTestJSON), &want)
	for _, readOnly := range []string{"id", "monitorStatus", "createdAt", "updatedAt"} {
		delete(want.Data, readOnly)
	}
	encoded, _ := json.Marshal(r.d.Update.project(body))
	var got map[string]any
	_ = json.Unmarshal(encoded, &got)
	if !reflect.DeepEqual(got, want.Data) {
		t.Fatalf("round trip mismatch\n got: %#v\nwant: %#v", got, want.Data)
	}
}

func TestSyntheticTestSecretVariableIsWriteOnly(t *testing.T) {
	r := generatedResource(t, "synthetic_test", "")
	variables := nestedAttributes(r.schema(context.Background()).Attributes["variables"])
	if !nestedAttributes(variables["secret"])["value"].IsWriteOnly() || nestedAttributes(variables["local"])["value"].IsWriteOnly() {
		t.Fatal("only the value of a secret variable is write-only")
	}
}
