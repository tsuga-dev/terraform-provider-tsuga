// Generated from the Terraform provider resource registry.
export type ResourceType = "tsuga_dashboard" | "tsuga_metric_route" | "tsuga_monitor" | "tsuga_notification_integration" | "tsuga_notification_rule" | "tsuga_notification_silence" | "tsuga_route" | "tsuga_rum_route" | "tsuga_slo" | "tsuga_span_route" | "tsuga_synthetic_secret" | "tsuga_synthetic_test" | "tsuga_synthetic_variable";
export declare const resourceTypes: readonly ResourceType[];

export interface ExportOptions {
  /** Terraform local resource name. Defaults to "exported". */
  resourceName?: string;
  /** Include the existing resource's import block. Defaults to false. */
  includeImport?: boolean;
}
export interface ExportVariable {
  name: string;
  path: string;
  sensitive: boolean;
}
export interface ExportResult {
  hcl: string;
  /** Inputs the API cannot export, declared as variables without defaults. */
  variables: ExportVariable[];
  warnings: string[];
}
export type WasmSource = ArrayBuffer | Uint8Array<ArrayBuffer> | WebAssembly.Module | Response;
export interface TerraformExporter {
  /** Pass the single public API resource object, without its data envelope. */
  exportResource(type: ResourceType, resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  /** Release every loaded Go runtime. Calling this more than once is safe. */
  close(): Promise<void>;
  exportDashboard(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportMetricRoute(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportMonitor(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportNotificationIntegration(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportNotificationRule(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportNotificationSilence(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportRoute(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportRumRoute(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportSlo(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportSpanRoute(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportSyntheticSecret(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportSyntheticTest(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportSyntheticVariable(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
}
/** Each resource type loads its own WASM lazily. Pass a loader to override the dist/wasm/<type>.wasm fetch. */
export declare function createTerraformExporter(source?: (resourceType: ResourceType) => WasmSource | Promise<WasmSource>): Promise<TerraformExporter>;
