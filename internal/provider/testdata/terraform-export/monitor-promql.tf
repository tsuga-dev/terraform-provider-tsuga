resource "tsuga_monitor" "monitor_promql" {
  cluster_ids = []
  configuration = {
    promql = {
      conditions = [{
        formula   = "q1"
        operator  = "greater_than"
        threshold = 0
      }]
      consecutive_windows = 1
      no_data_behavior    = "resolve"
      query               = "sum by (service) (rate(http_server_requests_total{status=\"500\"}[10m]))"
    }
  }
  name        = "Example"
  owner       = "team-123"
  permissions = "all"
  priority    = 1
  tags        = []
}

import {
  to = tsuga_monitor.monitor_promql
  id = "resource-123"
}
