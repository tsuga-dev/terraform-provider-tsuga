resource "tsuga_route" "route" {
  name       = "my-route-name"
  owner      = "abc-123-def"
  is_enabled = true
  query      = "context.team:my-team-name"

  processors = [
    {
      mapper = {
        id = "message-standardizer"
        params = {
          map_attributes = {
            attributes = [
              {
                origin_attribute = "msg"
                target_attribute = "message"
              }
            ]
          }
        }
      }
    },
    {
      parse_attribute = {
        id = "nginx-parser"
        params = {
          grok = {
            attribute_name = "message"
            rules = [
              "%%{GREEDYDATA:timestamp} \\[%%{WORD:level}\\] %%{GREEDYDATA:error.message}, client: %%{IP:network.source.ip}, server: %%{NOTSPACE:http.server}, request: \"%%{WORD:http.method} %%{NOTSPACE:http.url} HTTP\\/%%{NUMBER:http.version:number}\", host: \"%%{NOTSPACE:http.host}\"",
              "%%{GREEDYDATA:timestamp} \\[%%{WORD:level}\\] %%{GREEDYDATA:error.message}",
            ]
          }
        }
      }
    },
    {
      creator = {
        id = "audit-log-message-creator"
        params = {
          format_string = {
            target_attribute = "message"
            format_string    = "{{user}} has successfully {{action.outcome}} {{asset.name}} at {{timestamp}}"
          }
        }
      }
    },
    {
      creator = {
        id = "latency-creator"
        params = {
          math_formula = {
            target_attribute = "latency"
            formula          = "{{intake.latency_s}} * 1000 + {{processing.latency_ms}} + {{store.latency_ms}}"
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
    },
    {
      split = {
        id = "otel-splitter"
        params = {
          items = [
            {
              query = "scope.name:*"
              processors = [
                {
                  mapper = {
                    id = "otel-severity-mapper"
                    params = {
                      map_level = {
                        attribute_name = "severity"
                      }
                    }
                  }
                }
              ]
            },
            {
              query = "*"
              processors = [
                {
                  mapper = {
                    id = "custom-level-mapper"
                    params = {
                      map_level = {
                        attribute_name = "my-level"
                      }
                    }
                  }
                }
              ]
            }
          ]
        }
      }
    }
  ]
}
