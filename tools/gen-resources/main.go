// gen-resources emits internal/provider/resources_gen.go: a crudDescriptor for every resource of
// generator_config.yml that has no hand-written constructor.
package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

type opConfig struct {
	Path   string `yaml:"path"`
	Method string `yaml:"method"`
}

type resourceConfig struct {
	Create, Read, Update, Delete *opConfig
}

type config struct {
	Resources map[string]resourceConfig `yaml:"resources"`
}

func main() {
	if len(os.Args) != 5 {
		fatal(fmt.Errorf("usage: gen-resources <generator_config.yml> <openapi.json> <internal dir> <output.go>"))
	}
	out, err := generate(os.Args[1], os.Args[2], os.Args[3])
	if err != nil {
		fatal(err)
	}
	if err := os.WriteFile(os.Args[4], out, 0o644); err != nil {
		fatal(err)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "gen-resources:", err)
	os.Exit(1)
}

func pascal(name string) string {
	var b strings.Builder
	for _, p := range strings.Split(name, "_") {
		b.WriteString(strings.ToUpper(p[:1]) + p[1:])
	}
	return b.String()
}

var typeNameRE = regexp.MustCompile(`ProviderTypeName\s*\+\s*"_([a-z0-9_]+)"`)

// handwritten returns the resource names owned by hand-written code: a New<Name>Resource factory or a
// "_<name>" type name in a non-test, non-generated file of the provider package.
func handwritten(providerDir string) (map[string]bool, error) {
	files, err := filepath.Glob(filepath.Join(providerDir, "*.go"))
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	factories := map[string]bool{}
	fset := token.NewFileSet()
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") || strings.HasSuffix(f, "_gen.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		file, err := parser.ParseFile(fset, f, src, 0)
		if err != nil {
			return nil, err
		}
		for _, d := range file.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil && strings.HasPrefix(fn.Name.Name, "New") && strings.HasSuffix(fn.Name.Name, "Resource") {
				factories[fn.Name.Name] = true
			}
		}
		for _, m := range typeNameRE.FindAllStringSubmatch(string(src), -1) {
			out[m[1]] = true
		}
	}
	for f := range factories {
		out["factory:"+f] = true
	}
	return out, nil
}

type spec struct {
	Paths      map[string]map[string]json.RawMessage `json:"paths"`
	Components struct {
		Schemas map[string]schemaObj `json:"schemas"`
	} `json:"components"`
}

type schemaObj struct {
	Ref        string               `json:"$ref"`
	Properties map[string]schemaObj `json:"properties"`
	ReadOnly   bool                 `json:"readOnly"`
	AllOf      []schemaObj          `json:"allOf"`
	OneOf      []schemaObj          `json:"oneOf"`
	AnyOf      []schemaObj          `json:"anyOf"`
}

type operation struct {
	RequestBody struct {
		Ref     string `json:"$ref"`
		Content map[string]struct {
			Schema schemaObj `json:"schema"`
		} `json:"content"`
	} `json:"requestBody"`
	Responses map[string]struct {
		Content map[string]json.RawMessage `json:"content"`
	} `json:"responses"`
}

func (s *spec) operation(op *opConfig) (operation, error) {
	var o operation
	raw, ok := s.Paths[op.Path][strings.ToLower(op.Method)]
	if !ok {
		return o, fmt.Errorf("%s %s not in the OpenAPI spec", op.Method, op.Path)
	}
	err := json.Unmarshal(raw, &o)
	return o, err
}

// writable collects the top-level non-readOnly properties of a schema, merging allOf/oneOf/anyOf.
func (s *spec) writable(sc schemaObj, into map[string]bool, depth int) error {
	if depth > 10 {
		return fmt.Errorf("schema nesting too deep")
	}
	if sc.Ref != "" {
		name := strings.TrimPrefix(sc.Ref, "#/components/schemas/")
		ref, ok := s.Components.Schemas[name]
		if !ok {
			return fmt.Errorf("unresolved $ref %s", sc.Ref)
		}
		return s.writable(ref, into, depth+1)
	}
	for k, p := range sc.Properties {
		if p.Ref != "" {
			p = s.Components.Schemas[strings.TrimPrefix(p.Ref, "#/components/schemas/")]
		}
		if !p.ReadOnly {
			into[k] = true
		}
	}
	for _, group := range [][]schemaObj{sc.AllOf, sc.OneOf, sc.AnyOf} {
		for _, sub := range group {
			if err := s.writable(sub, into, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

var placeholderRE = regexp.MustCompile(`\{[^}]*\}`)

func checkPath(res, verb string, op *opConfig) error {
	if op == nil {
		return fmt.Errorf("%s: missing %s operation", res, verb)
	}
	for _, p := range placeholderRE.FindAllString(op.Path, -1) {
		if p != "{id}" {
			return fmt.Errorf("%s: %s path %s has unsupported placeholder %s", res, verb, op.Path, p)
		}
	}
	return nil
}

func (s *spec) fields(res, verb string, op *opConfig) ([]string, error) {
	o, err := s.operation(op)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", res, err)
	}
	ok := false
	for code, r := range o.Responses {
		if strings.HasPrefix(code, "2") {
			if _, json := r.Content["application/json"]; !json {
				return nil, fmt.Errorf("%s: %s responds %s without a JSON body (async or 204 writes are unsupported)", res, verb, code)
			}
			ok = true
		}
	}
	if !ok {
		return nil, fmt.Errorf("%s: %s has no 2xx response", res, verb)
	}
	if o.RequestBody.Ref != "" {
		return nil, fmt.Errorf("%s: %s requestBody $ref is unsupported", res, verb)
	}
	set := map[string]bool{}
	if body, has := o.RequestBody.Content["application/json"]; has {
		if err := s.writable(body.Schema, set, 0); err != nil {
			return nil, fmt.Errorf("%s: %w", res, err)
		}
	}
	names := make([]string, 0, len(set))
	for k := range set {
		names = append(names, k)
	}
	sort.Strings(names)
	return names, nil
}

func generate(configPath, specPath, internalDir string) ([]byte, error) {
	var cfg config
	raw, err := os.ReadFile(configPath)
	if err != nil {
		return nil, err
	}
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return nil, err
	}
	var sp spec
	raw, err = os.ReadFile(specPath)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &sp); err != nil {
		return nil, err
	}
	hand, err := handwritten(filepath.Join(internalDir, "provider"))
	if err != nil {
		return nil, err
	}

	names := make([]string, 0, len(cfg.Resources))
	for n := range cfg.Resources {
		names = append(names, n)
	}
	sort.Strings(names)

	var imports, entries, factories strings.Builder
	for _, name := range names {
		if hand[name] || hand["factory:New"+pascal(name)+"Resource"] {
			continue
		}
		rc := cfg.Resources[name]
		ops := []struct {
			verb string
			op   *opConfig
		}{{"create", rc.Create}, {"read", rc.Read}, {"update", rc.Update}, {"delete", rc.Delete}}
		for _, o := range ops {
			if err := checkPath(name, o.verb, o.op); err != nil {
				return nil, err
			}
			if _, err := sp.operation(o.op); err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
		}
		pkg := "resource_" + name
		schemaFn := pascal(name) + "ResourceSchema"
		src, err := os.ReadFile(filepath.Join(internalDir, pkg, name+"_resource_gen.go"))
		if err != nil {
			return nil, fmt.Errorf("%s: generated schema not found: %w", name, err)
		}
		if !strings.Contains(string(src), "func "+schemaFn+"(") {
			return nil, fmt.Errorf("%s: %s not found in %s", name, schemaFn, pkg)
		}
		if regexp.MustCompile(`schema\.Set(Nested)?Attribute\{`).Match(src) {
			return nil, fmt.Errorf("%s: set attributes are unsupported", name)
		}
		fmt.Fprintf(&imports, "\t\"terraform-provider-tsuga/internal/%s\"\n", pkg)
		cf, err := sp.fields(name, "create", rc.Create)
		if err != nil {
			return nil, err
		}
		uf, err := sp.fields(name, "update", rc.Update)
		if err != nil {
			return nil, err
		}
		// A named factory, as the Terraform export builds one wasm per resource from its factory's name.
		factory := "New" + pascal(name) + "Resource"
		fmt.Fprintf(&entries, "\t\t%s,\n", factory)
		fmt.Fprintf(&factories, "\nfunc %s() resource.Resource {\n\treturn newCRUDResource(crudDescriptor{\n\t\tName: %q,\n\t\tSchema: %s.%s,\n", factory, name, pkg, schemaFn)
		emit := func(field string, op *opConfig, fields []string) {
			fmt.Fprintf(&factories, "\t\t%s: crudOp{Method: %q, Path: %q", field, op.Method, op.Path)
			if fields != nil {
				fmt.Fprintf(&factories, ", Fields: %#v", fields)
			}
			factories.WriteString("},\n")
		}
		emit("Create", rc.Create, cf)
		emit("Read", rc.Read, nil)
		emit("Update", rc.Update, uf)
		emit("Delete", rc.Delete, nil)
		factories.WriteString("\t})\n}\n")
	}

	src := "// Code generated by tools/gen-resources. DO NOT EDIT.\n\npackage provider\n\nimport (\n" +
		imports.String() + "\n\t\"github.com/hashicorp/terraform-plugin-framework/resource\"\n)\n\n" +
		"func generatedResources() []func() resource.Resource {\n\treturn []func() resource.Resource{\n" +
		entries.String() + "\t}\n}\n" + factories.String()
	return format.Source([]byte(src))
}
