// Generated from the Terraform provider resource registry.
export type ResourceType = "tsuga_adaptive_notification_rule" | "tsuga_cloud_account" | "tsuga_custom_role" | "tsuga_custom_usage_tag" | "tsuga_dashboard" | "tsuga_dashboard_folder" | "tsuga_external_datastore_connection" | "tsuga_ingestion_api_key" | "tsuga_metric_route" | "tsuga_monitor" | "tsuga_monitor_folder" | "tsuga_notification_integration" | "tsuga_notification_rule" | "tsuga_notification_silence" | "tsuga_operation_api_key" | "tsuga_retention_policy" | "tsuga_route" | "tsuga_rum_public_token" | "tsuga_rum_route" | "tsuga_saml_config" | "tsuga_sensitive_data_scanner_rule" | "tsuga_slo" | "tsuga_span_route" | "tsuga_synthetic_secret" | "tsuga_synthetic_test" | "tsuga_synthetic_variable" | "tsuga_tag_policy" | "tsuga_team" | "tsuga_team_membership";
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
  exportAdaptiveNotificationRule(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportCloudAccount(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportCustomRole(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportCustomUsageTag(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportDashboard(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportDashboardFolder(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportExternalDatastoreConnection(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportIngestionApiKey(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportMetricRoute(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportMonitor(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportMonitorFolder(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportNotificationIntegration(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportNotificationRule(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportNotificationSilence(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportOperationApiKey(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportRetentionPolicy(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportRoute(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportRumPublicToken(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportRumRoute(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportSamlConfig(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportSensitiveDataScannerRule(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportSlo(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportSpanRoute(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportSyntheticSecret(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportSyntheticTest(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportSyntheticVariable(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportTagPolicy(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportTeam(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
  exportTeamMembership(resource: object | string, options?: ExportOptions): Promise<ExportResult>;
}
/** Each resource type loads its own WASM lazily. Pass a loader to override the dist/wasm/<type>.wasm fetch, or one WasmSource (e.g. dist/terraform-export.wasm) to serve every type from a single instance. */
export declare function createTerraformExporter(source?: ((resourceType: ResourceType) => WasmSource | Promise<WasmSource>) | WasmSource): Promise<TerraformExporter>;
