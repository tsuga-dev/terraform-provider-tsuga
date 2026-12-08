resource "tsuga_span_route" "span_route" {
  is_enabled = true
  name       = "Example"
  owner      = "team-123"
  processors = []
  query      = "*"
  tags       = []
}

import {
  to = tsuga_span_route.span_route
  id = "resource-123"
}
