# Terraform Tsuga Provider

This repository has Tsuga's Terraform provider. We aim at automatically generating this code as much as possible based on our OpenAPI spec.

To that end, read the "Updating" section.

## Updating

**Important:** Always follow all steps here.

First ensure that the repository has an up-to-date version of the OpenAPI spec.

Then run the codegen script:

```bash
sh codegen.sh
```

Note: the codegen script only generates the resources in the `resources:` block of `generator_config.yml` (`tools/sync-generator-config.js` appends the new CRUD resources of the spec to it); for other resources, update the code manually. The `data_sources:` block is derived from the OpenAPI spec by `tools/gen-data-source-config.js` (every by-id and list GET, minus the tags and endpoints excluded with a reason in `tools/api-coverage-ignore.json`), so do not edit it.

Remember to update the examples folder too.

Finally run the `docgen.sh` script, so that any examples and documentation that you included in the code be injected in the documentation.

## WebAssembly exports

Every resource can be exported from its public API JSON to Terraform HCL in a
browser using the generated `@tsuga/terraform-export` package. Run
`node wasm/build.mjs` to build it. See [the bindings guide](wasm/README.md) for
packaging, TypeScript usage, missing secret inputs, and verification.

## Example Validation

This repository includes automated validation of all Terraform examples to ensure they remain valid.

## Continuous Integration

The GitHub Actions CI pipeline includes:

- **Codegen Check**: Verifies that the codegen script has been run and all generated code is up-to-date
- **Terraform Validation**: Builds the provider and validates the Terraform configuration
- **Go Tests**: Runs Go tests and static analysis
- **OpenTofu Compatibility**: Validates all examples with the oldest supported OpenTofu version
- **Example Validation**: Validates that all examples are syntactically correct

All checks must pass before merging pull requests.

## Resources

- Terraform code generation tutorial: https://developer.hashicorp.com/terraform/plugin/code-generation/workflow-example
- Terraform spec generator from OpenAPI: https://developer.hashicorp.com/terraform/plugin/code-generation/openapi-generator#installation
- Terraform code generator: https://developer.hashicorp.com/terraform/plugin/code-generation/framework-generator#installation
