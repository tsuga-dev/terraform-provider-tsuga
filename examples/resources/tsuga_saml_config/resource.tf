resource "tsuga_saml_config" "example" {
  domains           = ["example.com"]
  identity_provider = "okta"
  idp_entity_id     = "http://www.okta.com/exk1abcd2EFGH3ijk4l5"
  sso_url           = "https://example.okta.com/app/example_tsuga/exk1abcd2EFGH3ijk4l5/sso/saml"
  certificate       = <<-EOT
    -----BEGIN CERTIFICATE-----
    MIIDqDCCApCgAwIBAgIGAY...
    -----END CERTIFICATE-----
  EOT

  jit_config = {
    enabled = {
      team_assignment = {
        attribute_name   = "groups"
        fallback_team_id = "abc-123-def"
      }
      global_role_assignment = {
        default_role = {
          type = "teams_only"
        }
      }
    }
  }
}
