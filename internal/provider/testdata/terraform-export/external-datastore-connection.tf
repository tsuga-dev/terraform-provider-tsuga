resource "tsuga_external_datastore_connection" "external_datastore_connection" {
  cluster_id = "cluster-123"
  connection_params = {
    postgres = {
      db_name     = "orders"
      host        = "orders.example.com"
      password    = var.tsuga_external_datastore_connection_external_datastore_connection_input_1
      port        = 5432
      ssl_require = true
      user        = "tsuga"
    }
  }
  enabled_for_aggregation_widgets = true
  name                            = "Orders database"
  owner                           = "team-123"
}

variable "tsuga_external_datastore_connection_external_datastore_connection_input_1" {
  type        = string
  description = "Supply connection_params.postgres.password for the exported resource."
  nullable    = false
  sensitive   = true
}

import {
  to = tsuga_external_datastore_connection.external_datastore_connection
  id = "conn-123"
}
