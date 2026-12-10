resource "tsuga_saml_config" "saml_config" {
  certificate       = "MIIC"
  domains           = ["example.com"]
  identity_provider = "okta"
  idp_entity_id     = "http://www.okta.com/example"
  jit_config = {
    disabled = {}
  }
  sso_url = "https://example.okta.com/app/sso/saml"
}

import {
  to = tsuga_saml_config.saml_config
  id = "resource-123"
}
