# Secrets are write-only: they are sent to Tsuga but never stored in the plan or state.
# Bump `secrets_version` after rotating a secret so Terraform sends the new value.
resource "tsuga_external_datastore_connection" "orders" {
  name                            = "Orders database"
  cluster_id                      = "cluster-123"
  owner                           = "abc-123-def"
  secrets_version                 = "1"
  enabled_for_aggregation_widgets = true

  connection_params = {
    postgres = {
      user        = "tsuga"
      password    = "change-me"
      host        = "orders.example.com"
      port        = 5432
      db_name     = "orders"
      ssl_require = true
    }
  }
}
