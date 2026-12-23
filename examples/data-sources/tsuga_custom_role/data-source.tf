data "tsuga_custom_role" "on_call" {
  name = "platform-on-call"
}

# Give the role to the users that SAML just-in-time provisioning creates.
resource "tsuga_saml_config" "example" {
  domains           = ["example.com"]
  identity_provider = "okta"
  idp_entity_id     = "http://www.okta.com/exk1abcd2EFGH3ijk4l5"
  sso_url           = "https://example.okta.com/app/example_tsuga/exk1abcd2EFGH3ijk4l5/sso/saml"
  certificate       = file("okta.pem")

  jit_config = {
    enabled = {
      global_role_assignment = {
        default_role = {
          type           = "custom"
          custom_role_id = data.tsuga_custom_role.on_call.id
        }
      }
    }
  }
}
