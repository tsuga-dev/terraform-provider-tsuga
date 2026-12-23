#!/bin/bash
set -eux

# Add CRUD resources new in the spec to generator_config.yml and the CHANGELOG (idempotent).
node ./tools/sync-generator-config.js ./public-open-api.json ./generator_config.yml ./CHANGELOG.md

# Move inline schemas the hand-written provider code needs as named types into components (in place,
# a no-op once present), see EXTRACTIONS in the script.
node ./tools/extract-schemas.js ./public-open-api.json

# Derive the data_sources block of generator_config.yml from the spec.
node ./tools/gen-data-source-config.js

# Flatten top-level API responses by unwrapping {"data": {...}} envelopes into the top-level
# so tfplugingen generates flat schemas without duplicate nested data blocks.
TMP_SPEC="$(mktemp)"
node ./tools/flatten-data.js ./public-open-api.json >"$TMP_SPEC"

# Expand the discriminated oneOf request bodies tfplugingen cannot read into plain objects.
TMP_EXPANDED="$(mktemp)"
node ./tools/expand-oneof.js "$TMP_SPEC" >"$TMP_EXPANDED"
mv "$TMP_EXPANDED" "$TMP_SPEC"

# Generate the provider code spec
go tool -modfile=tools/go.mod tfplugingen-openapi generate \
	--config ./generator_config.yml \
	--output ./provider-code-spec.json \
	"$TMP_SPEC"

# Patch the provider code spec before Go generation
# - team datasource: sets $(id) and $(name) to computed_optional so users can look up a team by either field.
node ./tools/patch-provider-code-spec.js ./provider-code-spec.json "$TMP_SPEC"
rm -f "$TMP_SPEC"

# Generate the resources code
go tool -modfile=tools/go.mod tfplugingen-framework generate resources \
	--input ./provider-code-spec.json \
	--output ./internal

# Resources repeat nested shapes (dashboard visualizations, monitor links...): keep one Go type per
# shape. The Terraform export wasm compiles every resource, so each copy ships to browsers.
# The hand-written code of notification rules and integrations names the per-target types it would merge.
for gen in ./internal/resource_*/*_resource_gen.go; do
	case "$gen" in */resource_notification_rule/* | */resource_notification_integration/*) continue ;; esac
	node ./tools/dedupe-generated-types.js "$gen"
	gofmt -w "$gen"
done

# Resources without hand-written code run on the shared CRUD runtime of internal/provider/crud_resource.go.
go run -C tools ./gen-resources ../generator_config.yml ../public-open-api.json ../internal ../internal/provider/resources_gen.go

# Generate the data sources code
go tool -modfile=tools/go.mod tfplugingen-framework generate data-sources \
	--input ./provider-code-spec.json \
	--output ./internal

# Same as for the resources: every copy of a type ships in the provider binary.
for gen in ./internal/datasource_*/*_data_source_gen.go; do
	node ./tools/dedupe-generated-types.js "$gen"
	gofmt -w "$gen"
done

# Generate the API types of the notification rules (request and response bodies, discriminated
# target configs) from the spec without the flatten/expand rewrites, see oapi-codegen.yml.
go tool -modfile=tools/go.mod oapi-codegen --config ./oapi-codegen.yml ./public-open-api.json

# The normalizer unit allow-lists (a cross-field rule of the tsuga_dashboard normalizers, which
# tfplugingen cannot express) come from the spec.
node ./tools/gen-normalizer-units.js ./public-open-api.json
gofmt -w ./internal/normalizer/units_gen.go

# Register the generated data sources.
node ./tools/gen-data-sources.js
gofmt -w ./internal/provider/data_sources_gen.go
