resource "tsuga_rum_route" "rum_route" {
  name       = "my-rum-route-name"
  owner      = "abc-123-def"
  is_enabled = true
  query      = "context.team:my-team-name"

  processors = [
    {
      mapper = {
        id = "attribute-standardizer"
        params = {
          map_attributes = {
            attributes = [
              {
                origin_attribute = "svc"
                target_attribute = "service.name"
              }
            ]
          }
        }
      }
    }
  ]
}
