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
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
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
	r.Create(ctx, resource.CreateRequest{Plan: build(tftypes.UnknownValue, "n1")}, &createResp)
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
	r.Update(ctx, resource.UpdateRequest{Plan: build("a b", "n2"), State: state("a b")}, &updateResp)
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
