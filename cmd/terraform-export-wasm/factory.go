//go:build js && wasm

package main

import (
	"context"
	"terraform-provider-tsuga/internal/provider"
)

// wasm/build.mjs overlays this file per resource type with provider.ExportTerraformResource
// so the linker drops every other resource.
func exportTerraform(ctx context.Context, req provider.TerraformExportRequest) (provider.TerraformExportResult, error) {
	return provider.ExportTerraform(ctx, req)
}
