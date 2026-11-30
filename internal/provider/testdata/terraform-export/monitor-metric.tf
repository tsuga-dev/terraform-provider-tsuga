resource "tsuga_monitor" "monitor_metric" {
  cluster_ids = []
  configuration = {
    metric = {
      aggregation_alert_logic = "no_aggregation"
      conditions = [{
        formula   = "q1"
        operator  = "greater_than"
        threshold = 0
      }]
      group_by_fields  = []
      no_data_behavior = "resolve"
      queries = [{
        aggregate = {
          count = {}
        }
        filter = "level:ERROR"
      }]
      timeframe = 5
    }
  }
  folder_id   = "folder-123"
  message     = "Literal $${service} and %%{ if x }\n\"quoted\" \\ unicode 🌲"
  name        = "Example"
  owner       = "team-123"
  permissions = "all"
  priority    = 1
  tags        = []
}

import {
  to = tsuga_monitor.monitor_metric
  id = "resource-123"
}
