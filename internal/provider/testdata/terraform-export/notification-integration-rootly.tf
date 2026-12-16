resource "tsuga_notification_integration" "notification_integration_rootly" {
  name  = "Example"
  owner = "team-123-abc"
  setting = {
    rootly = {
      token = var.tsuga_notification_integration_notification_integration_rootly_input_1
    }
  }
}

variable "tsuga_notification_integration_notification_integration_rootly_input_1" {
  type        = string
  description = "Supply setting.rootly.token for the exported resource."
  nullable    = false
  sensitive   = true
}

import {
  to = tsuga_notification_integration.notification_integration_rootly
  id = "resource-123"
}
