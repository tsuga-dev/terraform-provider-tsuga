// Generated from the Terraform provider resource registry.
export const resourceTypes = Object.freeze(["tsuga_dashboard","tsuga_metric_route","tsuga_monitor","tsuga_notification_integration","tsuga_notification_rule","tsuga_notification_silence","tsuga_route","tsuga_rum_route","tsuga_slo","tsuga_span_route","tsuga_synthetic_secret","tsuga_synthetic_test","tsuga_synthetic_variable"]);
export function bindResources(exportResource) {
  return {
    exportDashboard: (resource, options) => exportResource("tsuga_dashboard", resource, options),
    exportMetricRoute: (resource, options) => exportResource("tsuga_metric_route", resource, options),
    exportMonitor: (resource, options) => exportResource("tsuga_monitor", resource, options),
    exportNotificationIntegration: (resource, options) => exportResource("tsuga_notification_integration", resource, options),
    exportNotificationRule: (resource, options) => exportResource("tsuga_notification_rule", resource, options),
    exportNotificationSilence: (resource, options) => exportResource("tsuga_notification_silence", resource, options),
    exportRoute: (resource, options) => exportResource("tsuga_route", resource, options),
    exportRumRoute: (resource, options) => exportResource("tsuga_rum_route", resource, options),
    exportSlo: (resource, options) => exportResource("tsuga_slo", resource, options),
    exportSpanRoute: (resource, options) => exportResource("tsuga_span_route", resource, options),
    exportSyntheticSecret: (resource, options) => exportResource("tsuga_synthetic_secret", resource, options),
    exportSyntheticTest: (resource, options) => exportResource("tsuga_synthetic_test", resource, options),
    exportSyntheticVariable: (resource, options) => exportResource("tsuga_synthetic_variable", resource, options),
  };
}
