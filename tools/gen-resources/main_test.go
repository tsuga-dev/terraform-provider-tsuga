package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testConfig = `resources:
  zeta:
    create: {path: /v1/zetas, method: POST}
    read: {path: "/v1/zetas/{id}", method: GET}
    update: {path: "/v1/zetas/{id}", method: PUT}
    delete: {path: "/v1/zetas/{id}", method: DELETE}
  alpha:
    create: {path: /v1/alphas, method: POST}
    read: {path: "/v1/alphas/{id}", method: GET}
    update: {path: "/v1/alphas/{id}", method: PUT}
    delete: {path: "/v1/alphas/{id}", method: DELETE}
  manual:
    create: {path: /v1/manuals, method: POST}
    read: {path: "/v1/manuals/{id}", method: GET}
    update: {path: "/v1/manuals/{id}", method: PUT}
    delete: {path: "/v1/manuals/{id}", method: DELETE}
`

const testSpec = `{"paths":{
 "/v1/zetas":{"post":` + `{"requestBody":{"content":{"application/json":{"schema":{"$ref":"#/components/schemas/Body"}}}},"responses":{"201":{"content":{"application/json":{}}}}}` + `},
 "/v1/zetas/{id}":{"get":{},"delete":{},"put":` + `{"requestBody":{"content":{"application/json":{"schema":{"$ref":"#/components/schemas/Body"}}}},"responses":{"200":{"content":{"application/json":{}}}}}` + `},
 "/v1/alphas":{"post":` + `{"requestBody":{"content":{"application/json":{"schema":{"$ref":"#/components/schemas/Body"}}}},"responses":{"200":{"content":{"application/json":{}}}}}` + `},
 "/v1/alphas/{id}":{"get":{},"delete":{},"put":` + `{"requestBody":{"content":{"application/json":{"schema":{"$ref":"#/components/schemas/Body"}}}},"responses":{"200":{"content":{"application/json":{}}}}}` + `}
},"components":{"schemas":{"Body":{"properties":{"name":{},"id":{"readOnly":true},"createdAt":{"readOnly":true},"owner":{}}}}}}`

func fixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	write := func(p, s string) {
		p = filepath.Join(dir, "internal", p)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("provider/manual_resource.go", "package provider\nfunc NewManualResource() int { return 0 }\n")
	for _, n := range []string{"zeta", "alpha", "manual"} {
		write("resource_"+n+"/"+n+"_resource_gen.go", "package resource_"+n+"\nfunc "+pascal(n)+"ResourceSchema() {}\n")
	}
	if err := os.WriteFile(filepath.Join(dir, "config.yml"), []byte(testConfig), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "spec.json"), []byte(testSpec), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func run(t *testing.T, dir string) string {
	t.Helper()
	out, err := generate(filepath.Join(dir, "config.yml"), filepath.Join(dir, "spec.json"), filepath.Join(dir, "internal"))
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestHandwrittenWinsAndOutputIsDeterministic(t *testing.T) {
	dir := fixture(t)
	a := run(t, dir)
	if b := run(t, dir); a != b {
		t.Fatal("output differs between runs")
	}
	if strings.Contains(a, "resource_manual") {
		t.Fatal("hand-written resource was generated")
	}
	if strings.Index(a, `"alpha"`) > strings.Index(a, `"zeta"`) || !strings.Contains(a, `"alpha"`) {
		t.Fatalf("entries missing or unsorted:\n%s", a)
	}
	if !strings.Contains(a, `[]string{"name", "owner"}`) || strings.Contains(a, "createdAt") {
		t.Fatalf("readOnly fields must be excluded:\n%s", a)
	}
	if !strings.Contains(a, "func NewAlphaResource() resource.Resource {") || !strings.Contains(a, "\t\tNewAlphaResource,\n") {
		t.Fatalf("each resource needs a named factory:\n%s", a)
	}
}

func TestRejectsRequestBodyRef(t *testing.T) {
	dir := fixture(t)
	spec := strings.Replace(testSpec, `"/v1/alphas":{"post":{"requestBody":{"content"`, `"/v1/alphas":{"post":{"requestBody":{"$ref":"#/components/requestBodies/B","content"`, 1)
	if err := os.WriteFile(filepath.Join(dir, "spec.json"), []byte(spec), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := generate(filepath.Join(dir, "config.yml"), filepath.Join(dir, "spec.json"), filepath.Join(dir, "internal")); err == nil || !strings.Contains(err.Error(), "requestBody $ref is unsupported") {
		t.Fatalf("want requestBody $ref error, got %v", err)
	}
}

func TestRejectsReadOrDeletePathMissingFromSpec(t *testing.T) {
	for _, c := range []struct{ old, new string }{
		{`"/v1/alphas/{id}", method: GET`, `"/v1/gone/{id}", method: GET`},
		{`"/v1/alphas/{id}", method: DELETE`, `"/v1/gone/{id}", method: DELETE`},
	} {
		dir := fixture(t)
		cfg := strings.Replace(testConfig, c.old, c.new, 1)
		if err := os.WriteFile(filepath.Join(dir, "config.yml"), []byte(cfg), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := generate(filepath.Join(dir, "config.yml"), filepath.Join(dir, "spec.json"), filepath.Join(dir, "internal")); err == nil || !strings.Contains(err.Error(), "not in the OpenAPI spec") {
			t.Fatalf("%s: want not-in-spec error, got %v", c.new, err)
		}
	}
}

func TestPropertyRefToReadOnlyIsExcluded(t *testing.T) {
	dir := fixture(t)
	spec := strings.Replace(testSpec, `"createdAt":{"readOnly":true}`, `"createdAt":{"$ref":"#/components/schemas/RO"}`, 1)
	spec = strings.Replace(spec, `"components":{"schemas":{`, `"components":{"schemas":{"RO":{"readOnly":true},`, 1)
	if err := os.WriteFile(filepath.Join(dir, "spec.json"), []byte(spec), 0o644); err != nil {
		t.Fatal(err)
	}
	a := run(t, dir)
	if !strings.Contains(a, `[]string{"name", "owner"}`) || strings.Contains(a, "createdAt") {
		t.Fatalf("$ref readOnly property must be excluded:\n%s", a)
	}
}

func TestRejectsUnsupportedShapes(t *testing.T) {
	dir := fixture(t)
	cfg := strings.Replace(testConfig, `"/v1/alphas/{id}", method: GET`, `"/v1/alphas/{id}/{other}", method: GET`, 1)
	if err := os.WriteFile(filepath.Join(dir, "config.yml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := generate(filepath.Join(dir, "config.yml"), filepath.Join(dir, "spec.json"), filepath.Join(dir, "internal")); err == nil || !strings.Contains(err.Error(), "placeholder") {
		t.Fatalf("want placeholder error, got %v", err)
	}
}
