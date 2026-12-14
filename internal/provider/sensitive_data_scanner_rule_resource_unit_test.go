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

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
)

func TestSensitiveDataScannerRuleRoundTrip(t *testing.T) {
	for _, config := range []string{
		`{"type": "full-redact", "placeholder": "[REDACTED]"}`,
		`{"type": "partial-redact", "subtype": "leave-prefix", "maskLength": 4}`,
		`{"type": "hash"}`,
		`{"type": "no-action"}`,
	} {
		raw := `{"data": {"key": "email", "name": "Email address", "category": "personal-information",
		  "example": "john.doe@example.com", "regexp": "[a-z]+@[a-z]+",
		  "logs": {"isEnabled": true, "config": ` + config + `},
		  "spans": {"isEnabled": false, "config": ` + config + `}}}`

		state, diags := parseSensitiveDataScannerRuleResponse(context.Background(), strings.NewReader(raw))
		if diags.HasError() {
			t.Fatalf("unexpected diagnostics: %v", diags)
		}
		got, diags := expandSensitiveDataScannerRule(context.Background(), state)
		if diags.HasError() {
			t.Fatalf("unexpected diagnostics: %v", diags)
		}

		var want struct{ Data map[string]any }
		_ = json.Unmarshal([]byte(raw), &want)
		for _, readOnly := range []string{"key", "name", "category", "example", "regexp"} {
			delete(want.Data, readOnly)
		}
		encoded, _ := json.Marshal(got)
		var normalized map[string]any
		_ = json.Unmarshal(encoded, &normalized)
		if !reflect.DeepEqual(normalized, want.Data) {
			t.Fatalf("round trip mismatch\n got: %#v\nwant: %#v", normalized, want.Data)
		}
	}
}

func TestSensitiveDataScannerRuleDeleteResetsDefaults(t *testing.T) {
	ctx := context.Background()
	var method, urlPath string
	var body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		method, urlPath = request.Method, request.URL.Path
		raw, _ := io.ReadAll(request.Body)
		_ = json.Unmarshal(raw, &body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data": {}}`))
	}))
	defer server.Close()

	r := &sensitiveDataScannerRuleResource{client: &TsugaClient{BaseURL: server.URL}}
	var sr resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &sr)
	state, diags := parseSensitiveDataScannerRuleResponse(ctx, strings.NewReader(`{"data": {"key": "email", "name": "Email address",
	  "category": "personal-information", "example": "john.doe@example.com",
	  "logs": {"isEnabled": true, "config": {"type": "hash"}}, "spans": {"isEnabled": true, "config": {"type": "hash"}}}}`))
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	raw, err := state.ToTerraformValue(ctx)
	if err != nil {
		t.Fatal(err)
	}

	var resp resource.DeleteResponse
	r.Delete(ctx, resource.DeleteRequest{State: tfsdk.State{Schema: sr.Schema, Raw: raw}}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	want := map[string]any{
		"logs":  map[string]any{"isEnabled": false, "config": map[string]any{"type": "no-action"}},
		"spans": map[string]any{"isEnabled": false, "config": map[string]any{"type": "no-action"}},
	}
	if method != http.MethodPut || urlPath != "/v1/sensitive-data-scanner-rules/email" || !reflect.DeepEqual(body, want) {
		t.Fatalf("got %s %s %#v", method, urlPath, body)
	}
}
