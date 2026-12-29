package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func TestSyntheticSecretLifecycle(t *testing.T) {
	ctx := context.Background()
	var calls []recordedCall
	isSecret := "true"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		raw, _ := io.ReadAll(req.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		calls = append(calls, recordedCall{req.Method, req.URL.EscapedPath(), body})
		// No response carries the value of a secret.
		_, _ = io.WriteString(w, `{"data":{"id":"variable-1","name":"TOKEN","owner":"team-1","isSecret":`+isSecret+`,"createdAt":"c","updatedAt":"u"}}`)
	}))
	defer server.Close()
	r := NewSyntheticSecretResource().(*syntheticVariableResource)
	r.client = &TsugaClient{BaseURL: server.URL, Token: "t"}

	s := r.schema(ctx)
	rawType := s.Type().TerraformType(ctx)
	// As Terraform does, the plan and the state hold null for the write-only value.
	raw := func(id, value, computed any) tftypes.Value {
		return tftypes.NewValue(rawType, map[string]tftypes.Value{
			"id":              tftypes.NewValue(tftypes.String, id),
			"name":            tftypes.NewValue(tftypes.String, "TOKEN"),
			"owner":           tftypes.NewValue(tftypes.String, "team-1"),
			"value":           tftypes.NewValue(tftypes.String, value),
			"secrets_version": tftypes.NewValue(tftypes.String, nil),
			"created_at":      tftypes.NewValue(tftypes.String, computed),
			"updated_at":      tftypes.NewValue(tftypes.String, computed),
		})
	}
	config := tfsdk.Config{Schema: s, Raw: raw(nil, "s3cret", nil)}
	expectCall := func(i int, method, path string, body map[string]any) {
		t.Helper()
		if c := calls[i]; c.Method != method || c.Path != path || !reflect.DeepEqual(c.Body, body) {
			t.Fatalf("call %d = %+v, want %s %s %v", i, c, method, path, body)
		}
	}

	createResp := resource.CreateResponse{State: tfsdk.State{Schema: s, Raw: tftypes.NewValue(rawType, nil)}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: raw(tftypes.UnknownValue, nil, tftypes.UnknownValue)}, Config: config}, &createResp)
	if createResp.Diagnostics.HasError() {
		t.Fatal(createResp.Diagnostics)
	}
	expectCall(0, "POST", "/v1/synthetic-variables", map[string]any{"name": "TOKEN", "owner": "team-1", "isSecret": true, "value": "s3cret"})
	var value types.String
	if diags := createResp.State.GetAttribute(ctx, path.Root("value"), &value); diags.HasError() || !value.IsNull() {
		t.Fatalf("the state holds no secret value, got %s %v", value, diags)
	}

	updateResp := resource.UpdateResponse{State: createResp.State}
	r.Update(ctx, resource.UpdateRequest{Plan: tfsdk.Plan{Schema: s, Raw: raw("variable-1", nil, tftypes.UnknownValue)}, Config: config, State: createResp.State}, &updateResp)
	if updateResp.Diagnostics.HasError() {
		t.Fatal(updateResp.Diagnostics)
	}
	expectCall(1, "PATCH", "/v1/synthetic-variables/variable-1", map[string]any{"name": "TOKEN", "value": "s3cret"})

	isSecret = "false"
	readResp := resource.ReadResponse{State: updateResp.State}
	r.Read(ctx, resource.ReadRequest{State: updateResp.State}, &readResp)
	if got := readResp.Diagnostics.Errors(); len(got) != 1 || !strings.Contains(got[0].Detail(), "manage it with tsuga_synthetic_variable") {
		t.Fatalf("a variable that is not secret is refused, got %v", readResp.Diagnostics)
	}
}

func TestSyntheticVariableIsCreatedNonSecret(t *testing.T) {
	ctx := context.Background()
	var created map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodPost {
			_ = json.NewDecoder(req.Body).Decode(&created)
		}
		// Only a GET returns the value.
		_, _ = io.WriteString(w, `{"data":{"id":"variable-1","name":"URL","owner":"team-1","isSecret":false,"createdAt":"c","updatedAt":"u"}}`)
	}))
	defer server.Close()
	r := NewSyntheticVariableResource().(*syntheticVariableResource)
	r.client = &TsugaClient{BaseURL: server.URL, Token: "t"}

	s := r.schema(ctx)
	rawType := s.Type().TerraformType(ctx)
	raw := func(computed any) tftypes.Value {
		return tftypes.NewValue(rawType, map[string]tftypes.Value{
			"id":         tftypes.NewValue(tftypes.String, computed),
			"name":       tftypes.NewValue(tftypes.String, "URL"),
			"owner":      tftypes.NewValue(tftypes.String, "team-1"),
			"value":      tftypes.NewValue(tftypes.String, "https://example.com"),
			"created_at": tftypes.NewValue(tftypes.String, computed),
			"updated_at": tftypes.NewValue(tftypes.String, computed),
		})
	}
	resp := resource.CreateResponse{State: tfsdk.State{Schema: s, Raw: tftypes.NewValue(rawType, nil)}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: raw(tftypes.UnknownValue)}, Config: tfsdk.Config{Schema: s, Raw: raw(nil)}}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	if want := map[string]any{"name": "URL", "owner": "team-1", "isSecret": false, "value": "https://example.com"}; !reflect.DeepEqual(created, want) {
		t.Fatalf("created %v, want %v", created, want)
	}
	var value types.String
	if diags := resp.State.GetAttribute(ctx, path.Root("value"), &value); diags.HasError() || value.ValueString() != "https://example.com" {
		t.Fatalf("the state holds the value, got %s %v", value, diags)
	}

	updateResp := resource.UpdateResponse{State: resp.State}
	r.Update(ctx, resource.UpdateRequest{Plan: tfsdk.Plan{Schema: s, Raw: raw("variable-1")}, Config: tfsdk.Config{Schema: s, Raw: raw(nil)}, State: resp.State}, &updateResp)
	if diags := updateResp.State.GetAttribute(ctx, path.Root("value"), &value); updateResp.Diagnostics.HasError() || diags.HasError() || value.ValueString() != "https://example.com" {
		t.Fatalf("the state keeps the value on update, got %s %v %v", value, diags, updateResp.Diagnostics)
	}
}
