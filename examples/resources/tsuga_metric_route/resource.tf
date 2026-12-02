resource "tsuga_metric_route" "metric_route" {
  name              = "my-metric-route-name"
  owner             = "abc-123-def"
  is_enabled        = true
  metric_name_regex = "^http\\.server\\..*$"

  processors = [
    {
      mapper = {
        id = "service-name-mapper"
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
    },
    {
      parse_attribute = {
        id = "metric-name-parser"
        params = {
          subtype        = "grok"
          attribute_name = "metric.name"
          rules = [
            "%%{WORD:namespace}\\.%%{WORD:subsystem}\\.%%{GREEDYDATA:metric}",
          ]
        }
      }
    },
    {
      creator = {
        id = "unit-creator"
        params = {
          format_string = {
            target_attribute = "unit"
            format_string    = "{{namespace}}_{{subsystem}}_unit"
          }
        }
      }
    },
    {
      creator = {
        id = "severity-creator"
        params = {
          category = {
            target_attribute = "severity"
            clauses = [
              {
                query = "status_code:>=500"
                value = "error"
              },
              {
                query = "status_code:>=400"
                value = "warning"
              }
            ]
            default_value = "info"
          }
        }
      }
    }
  ]
}
