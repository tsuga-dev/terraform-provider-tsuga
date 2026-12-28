resource "tsuga_external_datastore_connection" "external_datastore_connection_sql_server" {
  cluster_id = "cluster-123"
  connection_params = {
    sql_server = {
      db_name  = "orders"
      host     = "orders.example.com"
      password = var.tsuga_external_datastore_connection_external_datastore_connection_sql_server_input_1
      port     = 1433
      user     = "tsuga"
    }
  }
  enabled_for_aggregation_widgets = true
  name                            = "Orders database"
  owner                           = "team-123"
}

variable "tsuga_external_datastore_connection_external_datastore_connection_sql_server_input_1" {
  type        = string
  description = "Supply connection_params.sql_server.password for the exported resource."
  nullable    = false
  sensitive   = true
}

import {
  to = tsuga_external_datastore_connection.external_datastore_connection_sql_server
  id = "conn-123"
}
