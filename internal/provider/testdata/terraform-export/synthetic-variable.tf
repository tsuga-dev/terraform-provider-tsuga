resource "tsuga_synthetic_variable" "synthetic_variable" {
  name  = "BASE_URL"
  owner = "team-123"
  value = "https://example.com"
}

import {
  to = tsuga_synthetic_variable.synthetic_variable
  id = "variable-1"
}
