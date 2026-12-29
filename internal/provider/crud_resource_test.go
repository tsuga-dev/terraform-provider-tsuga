package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"terraform-provider-tsuga/internal/resource_dashboard_folder"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

type recordedCall struct {
	Method string
	Path   string
	Body   map[string]any
}

func TestCRUDResourceLifecycle(t *testing.T) {
	ctx := context.Background()
	var calls []recordedCall
	missing := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		calls = append(calls, recordedCall{r.Method, r.URL.EscapedPath(), body})
		if missing {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		name := "n1"
		if r.Method == http.MethodPut {
			name = "n2"
		}
		_, _ = io.WriteString(w, `{"data":{"id":"a b","name":"`+name+`","owner":"team","tags":[]}}`)
	}))
	defer server.Close()

	d := crudDescriptor{
		Name:   "dashboard_folder",
		Schema: resource_dashboard_folder.DashboardFolderResourceSchema,
		Create: crudOp{Method: http.MethodPost, Path: "/v1/folders", Fields: []string{"name", "owner", "parentFolderId"}},
		Read:   crudOp{Method: http.MethodGet, Path: "/v1/folders/{id}"},
		Update: crudOp{Method: http.MethodPut, Path: "/v1/folders/{id}", Fields: []string{"name", "owner", "parentFolderId"}},
		Delete: crudOp{Method: http.MethodDelete, Path: "/v1/folders/{id}"},
	}
	r := newCRUDResource(d).(*crudResource)
	r.client = &TsugaClient{BaseURL: server.URL, Token: "t"}

	var meta resource.MetadataResponse
	r.Metadata(ctx, resource.MetadataRequest{ProviderTypeName: "tsuga"}, &meta)
	if meta.TypeName != "tsuga_dashboard_folder" {
		t.Fatalf("type name %q", meta.TypeName)
	}
	var sr resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &sr)
	if sr.Diagnostics.HasError() {
		t.Fatal(sr.Diagnostics)
	}
	rawType := sr.Schema.Type().TerraformType(ctx)
	objType := rawType.(tftypes.Object)

	build := func(id any, name string) tfsdk.Plan {
		vals := map[string]tftypes.Value{}
		for k, typ := range objType.AttributeTypes {
			vals[k] = tftypes.NewValue(typ, nil)
		}
		vals["name"] = tftypes.NewValue(tftypes.String, name)
		vals["owner"] = tftypes.NewValue(tftypes.String, "team")
		vals["id"] = tftypes.NewValue(tftypes.String, id)
		vals["tags"] = tftypes.NewValue(objType.AttributeTypes["tags"], []tftypes.Value{})
		return tfsdk.Plan{Schema: sr.Schema, Raw: tftypes.NewValue(rawType, vals)}
	}
	state := func(id string) tfsdk.State {
		p := build(id, "n1")
		return tfsdk.State{Schema: sr.Schema, Raw: p.Raw}
	}
	emptyState := tfsdk.State{Schema: sr.Schema, Raw: tftypes.NewValue(rawType, nil)}
	expectCall := func(i int, method, path string, body map[string]any) {
		t.Helper()
		if i >= len(calls) {
			t.Fatalf("missing call %d %s %s", i, method, path)
		}
		c := calls[i]
		if c.Method != method || c.Path != path || !reflect.DeepEqual(c.Body, body) {
			t.Fatalf("call %d = %+v, want %s %s %v", i, c, method, path, body)
		}
	}
	nameOf := func(s tfsdk.State) (n string) {
		_ = s.GetAttribute(ctx, path.Root("name"), &n)
		return
	}

	// create: unknown id, tags (computed) never sent
	createResp := resource.CreateResponse{State: emptyState}
	r.Create(ctx, resource.CreateRequest{Plan: build(tftypes.UnknownValue, "n1"), Config: tfsdk.Config(build(nil, "n1"))}, &createResp)
	if createResp.Diagnostics.HasError() {
		t.Fatal(createResp.Diagnostics)
	}
	expectCall(0, "POST", "/v1/folders", map[string]any{"name": "n1", "owner": "team"})
	if nameOf(createResp.State) != "n1" {
		t.Fatal("create state not set from response")
	}

	// read
	readResp := resource.ReadResponse{State: state("a b")}
	r.Read(ctx, resource.ReadRequest{State: state("a b")}, &readResp)
	if readResp.Diagnostics.HasError() {
		t.Fatal(readResp.Diagnostics)
	}
	expectCall(1, "GET", "/v1/folders/a%20b", nil)

	// update: id placeholder escaped, known computed tags projected away
	updateResp := resource.UpdateResponse{State: state("a b")}
	r.Update(ctx, resource.UpdateRequest{Plan: build("a b", "n2"), Config: tfsdk.Config(build(nil, "n2")), State: state("a b")}, &updateResp)
	if updateResp.Diagnostics.HasError() {
		t.Fatal(updateResp.Diagnostics)
	}
	expectCall(2, "PUT", "/v1/folders/a%20b", map[string]any{"name": "n2", "owner": "team"})
	if nameOf(updateResp.State) != "n2" {
		t.Fatal("update state not set from response")
	}

	// import
	importResp := resource.ImportStateResponse{State: emptyState}
	r.ImportState(ctx, resource.ImportStateRequest{ID: "xyz"}, &importResp)
	var id string
	_ = importResp.State.GetAttribute(ctx, path.Root("id"), &id)
	if id != "xyz" {
		t.Fatalf("imported id %q", id)
	}

	// delete
	deleteResp := resource.DeleteResponse{State: state("a b")}
	r.Delete(ctx, resource.DeleteRequest{State: state("a b")}, &deleteResp)
	if deleteResp.Diagnostics.HasError() {
		t.Fatal(deleteResp.Diagnostics)
	}
	expectCall(3, "DELETE", "/v1/folders/a%20b", map[string]any{})

	// 404: read drops the resource, delete succeeds
	missing = true
	readResp = resource.ReadResponse{State: state("a b")}
	r.Read(ctx, resource.ReadRequest{State: state("a b")}, &readResp)
	if readResp.Diagnostics.HasError() || !readResp.State.Raw.IsNull() {
		t.Fatalf("404 read: %v null=%v", readResp.Diagnostics, readResp.State.Raw.IsNull())
	}
	deleteResp = resource.DeleteResponse{State: state("a b")}
	r.Delete(ctx, resource.DeleteRequest{State: state("a b")}, &deleteResp)
	if deleteResp.Diagnostics.HasError() {
		t.Fatalf("404 delete: %v", deleteResp.Diagnostics)
	}
}

func TestCRUDResourceSchemaRequiresComputedID(t *testing.T) {
	r := newCRUDResource(crudDescriptor{Name: "x", Schema: resource_dashboard_folder.DashboardFolderResourceSchema})
	var sr resource.SchemaResponse
	r.Schema(context.Background(), resource.SchemaRequest{}, &sr)
	if sr.Diagnostics.HasError() {
		t.Fatal(sr.Diagnostics)
	}
}

func TestCRUDResourceSendsWriteOnlySecrets(t *testing.T) {
	ctx := context.Background()
	var bodies []map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		raw, _ := io.ReadAll(req.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		bodies = append(bodies, body)
		// No response carries a secret.
		_, _ = io.WriteString(w, `{"data":{"id":"s1","name":"n1","items":[{"name":"a"}]}}`)
	}))
	defer server.Close()

	fields := []string{"items", "name", "value"}
	r := newCRUDResource(crudDescriptor{
		Name: "secret",
		Schema: func(context.Context) schema.Schema {
			return schema.Schema{Attributes: map[string]schema.Attribute{
				"id":              schema.StringAttribute{Computed: true},
				"name":            schema.StringAttribute{Required: true},
				"value":           schema.StringAttribute{Required: true, Sensitive: true},
				"secrets_version": schema.StringAttribute{Optional: true},
				"items": schema.ListNestedAttribute{Required: true, NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"name":  schema.StringAttribute{Required: true},
					"token": schema.StringAttribute{Required: true, Sensitive: true},
				}}},
			}}
		},
		Create: crudOp{Method: http.MethodPost, Path: "/v1/secrets", Fields: fields},
		Read:   crudOp{Method: http.MethodGet, Path: "/v1/secrets/{id}"},
		Update: crudOp{Method: http.MethodPut, Path: "/v1/secrets/{id}", Fields: fields},
		Delete: crudOp{Method: http.MethodDelete, Path: "/v1/secrets/{id}"},
	}).(*crudResource)
	r.client = &TsugaClient{BaseURL: server.URL, Token: "t"}

	s := r.schema(ctx)
	rawType := s.Type().TerraformType(ctx)
	itemType := rawType.(tftypes.Object).AttributeTypes["items"].(tftypes.List).ElementType
	// As Terraform does, the plan and the state hold null for a write-only value.
	raw := func(id, value, token any) tftypes.Value {
		return tftypes.NewValue(rawType, map[string]tftypes.Value{
			"id":              tftypes.NewValue(tftypes.String, id),
			"name":            tftypes.NewValue(tftypes.String, "n1"),
			"value":           tftypes.NewValue(tftypes.String, value),
			"secrets_version": tftypes.NewValue(tftypes.String, "v1"),
			"items": tftypes.NewValue(tftypes.List{ElementType: itemType}, []tftypes.Value{tftypes.NewValue(itemType, map[string]tftypes.Value{
				"name":  tftypes.NewValue(tftypes.String, "a"),
				"token": tftypes.NewValue(tftypes.String, token),
			})}),
		})
	}
	config := tfsdk.Config{Schema: s, Raw: raw(nil, "s3cret", "t0ken")}
	sent := map[string]any{"name": "n1", "value": "s3cret", "items": []any{map[string]any{"name": "a", "token": "t0ken"}}}
	checkState := func(state tfsdk.State) {
		t.Helper()
		var value, version types.String
		if diags := state.GetAttribute(ctx, path.Root("value"), &value); diags.HasError() {
			t.Fatal(diags)
		}
		if diags := state.GetAttribute(ctx, path.Root("secrets_version"), &version); diags.HasError() {
			t.Fatal(diags)
		}
		if !value.IsNull() || version.ValueString() != "v1" {
			t.Fatalf("the state holds no secret and keeps secrets_version, got %s and %s", value, version)
		}
	}

	createResp := resource.CreateResponse{State: tfsdk.State{Schema: s, Raw: tftypes.NewValue(rawType, nil)}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: raw(tftypes.UnknownValue, nil, nil)}, Config: config}, &createResp)
	if createResp.Diagnostics.HasError() {
		t.Fatal(createResp.Diagnostics)
	}
	checkState(createResp.State)

	readResp := resource.ReadResponse{State: createResp.State}
	r.Read(ctx, resource.ReadRequest{State: createResp.State}, &readResp)
	if readResp.Diagnostics.HasError() {
		t.Fatal(readResp.Diagnostics)
	}
	checkState(readResp.State)

	updateResp := resource.UpdateResponse{State: readResp.State}
	r.Update(ctx, resource.UpdateRequest{Plan: tfsdk.Plan{Schema: s, Raw: raw("s1", nil, nil)}, Config: config, State: readResp.State}, &updateResp)
	if updateResp.Diagnostics.HasError() {
		t.Fatal(updateResp.Diagnostics)
	}
	checkState(updateResp.State)

	if !reflect.DeepEqual(bodies[0], sent) || !reflect.DeepEqual(bodies[2], sent) {
		t.Fatalf("create and update send the configured secrets, got %+v and %+v", bodies[0], bodies[2])
	}
}
