resource "tsuga_rum_route" "rum_route" {
  is_enabled = true
  name       = "Example"
  owner      = "team-123"
  processors = []
  query      = "*"
  tags       = []
}

import {
  to = tsuga_rum_route.rum_route
  id = "resource-123"
}
