resource "tsuga_notification_integration" "notification_integration_jira_service_management" {
  name  = "Example"
  owner = "team-123-abc"
  setting = {
    jira_service_management = {
      api_key = var.tsuga_notification_integration_notification_integration_jira_service_management_input_1
    }
  }
}

variable "tsuga_notification_integration_notification_integration_jira_service_management_input_1" {
  type        = string
  description = "Supply setting.jira_service_management.api_key for the exported resource."
  nullable    = false
  sensitive   = true
}

import {
  to = tsuga_notification_integration.notification_integration_jira_service_management
  id = "resource-123"
}
