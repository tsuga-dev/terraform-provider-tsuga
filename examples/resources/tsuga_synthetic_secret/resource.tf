# The value is write-only: Terraform sends it and never stores it.
resource "tsuga_synthetic_secret" "api_token" {
  name  = "TF_EXAMPLE_API_TOKEN"
  owner = "abc-123-def"
  value = "change-me"
}
