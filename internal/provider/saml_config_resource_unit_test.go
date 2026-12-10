package provider

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestSamlConfigRoundTrip(t *testing.T) {
	for _, jitConfig := range []string{
		`{"type": "disabled"}`,
		`{"type": "enabled",
		  "teamAssignment": {"attributeName": "groups", "fallbackTeamId": "team-1", "teamCreationEnabled": true},
		  "globalRoleAssignment": {"attributeName": "role", "defaultRole": {"type": "custom", "customRoleId": "role-1"}},
		  "teamRoleAssignment": {"defaultRole": "editor"}}`,
		`{"type": "enabled", "globalRoleAssignment": {"defaultRole": {"type": "public_viewer"}}}`,
	} {
		raw := `{"data": {"id": "saml-1", "domains": ["example.com"], "provider": "okta", "idpEntityId": "http://www.okta.com/x",
		  "ssoUrl": "https://example.okta.com/sso", "certificate": "MIIC", "jitConfig": ` + jitConfig + `}}`

		state, diags := parseSamlConfigResponse(context.Background(), strings.NewReader(raw))
		if diags.HasError() {
			t.Fatalf("unexpected diagnostics: %v", diags)
		}
		got, diags := expandSamlConfig(context.Background(), state)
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
