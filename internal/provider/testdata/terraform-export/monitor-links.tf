resource "tsuga_monitor" "monitor_links" {
  cluster_ids = []
  configuration = {
    certificate_expiry = {
      aggregation_alert_logic = "each"
      cloud_accounts          = ["cloud-123"]
      links = [{
        dashboard = {
          dashboard_id = "dashboard-123"
          label        = "Checkout overview"
        }
        }, {
        url = {
          label = "Runbook"
          url   = "https://example.com/runbook"
        }
      }]
      no_data_behavior    = "resolve"
      warn_before_in_days = 30
    }
  }
  dashboard_id = "dashboard-123"
  name         = "Example"
  owner        = "team-123"
  permissions  = "all"
  priority     = 1
  tags         = []
}

import {
  to = tsuga_monitor.monitor_links
  id = "resource-123"
}
