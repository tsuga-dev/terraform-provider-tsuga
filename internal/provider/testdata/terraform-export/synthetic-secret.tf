resource "tsuga_synthetic_secret" "synthetic_secret" {
  name  = "API_TOKEN"
  owner = "team-123"
  value = var.tsuga_synthetic_secret_synthetic_secret_input_1
}

variable "tsuga_synthetic_secret_synthetic_secret_input_1" {
  type        = string
  description = "Supply value for the exported resource."
  nullable    = false
  sensitive   = true
}

import {
  to = tsuga_synthetic_secret.synthetic_secret
  id = "variable-2"
}
