resource "tsuga_notification_rule" "notification_rule_jira_service_management" {
  cluster_ids_filter = []
  is_active          = true
  name               = "Example"
  owner              = "team-123"
  priorities_filter  = [1]
  targets = [{
    config = {
      jira_service_management = {
        integration_id = "integration-123"
        renotify = {
          mode                      = "each"
          renotification_states     = ["alert"]
          renotify_interval_minutes = 60
        }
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
  to = tsuga_notification_rule.notification_rule_jira_service_management
  id = "resource-123"
}
