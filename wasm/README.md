# Terraform export bindings

`@tsuga/terraform-export` converts Tsuga API resource objects to Terraform HCL
in a browser. The package ships one Go exporter WebAssembly module per resource
type (`dist/wasm/<resource_type>.wasm`), loaded lazily on first use, plus the full
`dist/terraform-export.wasm` containing every resource, and has no
runtime JavaScript dependencies.

## Build

From the provider repository, with Go and Node.js installed:

```sh
node wasm/build.mjs
```

This regenerates `wasm/generated/` from the provider resource registry and writes
the browser package to `wasm/dist/`. The generated files must stay in sync with
the provider registry.

The provider repository is the source of truth. The infrastructure-as-code
repository builds this package after provider changes merge and synchronizes
`dist/`, `package.json`, this README, and the license to the public
`tsuga-dev/terraform-wasm` repository.

## Use

```ts
import {createTerraformExporter} from '@tsuga/terraform-export'

const exporter = await createTerraformExporter()
const result = await exporter.exportResource('tsuga_dashboard', dashboard, {
  resourceName: 'api_overview',
  includeImport: true,
})

// result.hcl, result.variables, and result.warnings
await exporter.close()

// Optionally serve the modules yourself: bytes, a WebAssembly.Module or a Response
await createTerraformExporter(type => fetch(`/assets/${type}.wasm`))

// Or use the single module with every resource (about 100 MB), one instance for all types
await createTerraformExporter(await fetch('/assets/terraform-export.wasm'))
```


## Verification

```sh
go test ./...
node wasm/build.mjs
node --test wasm/test/browser.test.mjs
node --test wasm/test/terraform.test.mjs
```
