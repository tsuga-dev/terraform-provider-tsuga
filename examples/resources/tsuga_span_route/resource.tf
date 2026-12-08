resource "tsuga_span_route" "span_route" {
  name       = "my-span-route-name"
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
