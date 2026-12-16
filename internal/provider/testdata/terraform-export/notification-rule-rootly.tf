resource "tsuga_notification_rule" "notification_rule_rootly" {
  cluster_ids_filter = []
  is_active          = true
  name               = "Example"
  owner              = "team-123"
  priorities_filter  = [1]
  targets = [{
    config = {
      rootly = {
        integration_id = "integration-123"
      }
    }
    id = "target-1"
  }]
  teams_filter = {
    type = "all-teams"
  }
  transition_types_filter = ["triggered"]
}

import {
  to = tsuga_notification_rule.notification_rule_rootly
  id = "resource-123"
}
