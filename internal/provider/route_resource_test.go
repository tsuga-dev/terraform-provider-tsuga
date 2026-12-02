package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccRouteResource(t *testing.T) {
	teamName := fmt.Sprintf("test-%s", randomString(8))

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providerConfig + fmt.Sprintf(`
resource "tsuga_team" "test-team" {
  name = "%s"
  visibility = "public"
}

resource "tsuga_route" "test" {
  name       = "test-route"
  owner      = tsuga_team.test-team.id
  is_enabled = true
  query      = "true"

  processors = [
    {
      mapper = {
        id = "mapper-1"
        params = {
          map_attributes = {
            attributes = [
              {
                origin_attribute = "orig"
                target_attribute = "dest"
                keep_origin      = true
              }
            ]
          }
        }
      }
    },
    {
      parse_attribute = {
        id = "parser-1"
        params = {
          grok = {
            attribute_name = "message"
            rules          = ["%%%%{GREEDYDATA:message}"]
          }
        }
      }
    },
    {
      creator = {
        id = "creator-1"
        params = {
          format_string = {
            target_attribute = "formatted"
            format_string    = "val"
          }
        }
      }
    },
    {
      split = {
        id = "splitter-1"
        params = {
          items = [
            {
              query = "status:ok"
              processors = [
                {
                  mapper = {
                    id = "mapper-2"
                    params = {
                      map_level = {
                        attribute_name = "level"
                      }
                    }
                  }
                },
                {
                  split = {
                    id = "splitter-2"
                    params = {
                      items = [
                        {
                          query = "status:deep"
                          processors = [
                            {
                              mapper = {
                                id = "mapper-3"
                                params = {
                                  map_timestamp = {
                                    attribute_name = "ts_nested"
                                  }
                                }
                              }
                            }
                          ]
                        },
                        {
                          query      = "status:other"
                          processors = []
                        }
                      ]
                    }
                  }
                }
              ]
            },
            {
              query      = "status:other"
              processors = []
            }
          ]
        }
      }
    }
  ]
}
`, teamName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("tsuga_route.test", "name", "test-route"),
					resource.TestCheckResourceAttr("tsuga_route.test", "is_enabled", "true"),
					resource.TestCheckResourceAttr("tsuga_route.test", "processors.#", "4"),
					resource.TestCheckResourceAttr("tsuga_route.test", "processors.0.mapper.params.map_attributes.attributes.#", "1"),
					resource.TestCheckResourceAttr("tsuga_route.test", "processors.1.parse_attribute.params.grok.attribute_name", "message"),
					resource.TestCheckResourceAttr("tsuga_route.test", "processors.2.creator.params.format_string.target_attribute", "formatted"),
					resource.TestCheckResourceAttr("tsuga_route.test", "processors.3.split.params.items.#", "2"),
					resource.TestCheckResourceAttr("tsuga_route.test", "processors.3.split.params.items.0.processors.#", "2"),
					resource.TestCheckResourceAttr("tsuga_route.test", "processors.3.split.params.items.0.processors.1.split.params.items.0.processors.0.mapper.params.map_timestamp.attribute_name", "ts_nested"),
				),
			},
			{
				Config: providerConfig + fmt.Sprintf(`
resource "tsuga_team" "test-team" {
  name = "%s"
  visibility = "public"
}

resource "tsuga_route" "test" {
  name       = "test-route-updated"
  owner      = tsuga_team.test-team.id
  is_enabled = false
  query      = "severity:info"

  processors = [
    {
      mapper = {
        id = "mapper-1"
        params = {
          map_timestamp = {
            attribute_name = "ts"
          }
        }
      }
    },
    {
      parse_attribute = {
        id = "parser-1"
        params = {
          key_value = {
            source_attribute      = "msg"
            target_attribute      = "kv"
            key_value_splitter    = "="
            pairs_splitter        = ","
            accept_standalone_key = false
          }
        }
      }
    },
    {
      creator = {
        id = "creator-1"
        params = {
          math_formula = {
            target_attribute = "val"
            formula          = "1+1"
          }
        }
      }
    },
    {
      split = {
        id = "splitter-1"
        params = {
          items = [
            {
              query = "status:error"
              processors = [
                {
                  parse_attribute = {
                    id = "parser-2"
                    params = {
                      url = {
                        source_attribute = "url"
                      }
                    }
                  }
                }
              ]
            },
            {
              query      = "status:other"
              processors = []
            }
          ]
        }
      }
    }
  ]
}
`, teamName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("tsuga_route.test", "name", "test-route-updated"),
					resource.TestCheckResourceAttr("tsuga_route.test", "is_enabled", "false"),
					resource.TestCheckResourceAttr("tsuga_route.test", "processors.#", "4"),
					resource.TestCheckResourceAttr("tsuga_route.test", "processors.1.parse_attribute.params.key_value.target_attribute", "kv"),
					resource.TestCheckResourceAttr("tsuga_route.test", "processors.3.split.params.items.0.processors.0.parse_attribute.params.url.source_attribute", "url"),
				),
			},
		},
	})
}

func TestAccRouteResource_EmptyProcessors(t *testing.T) {
	teamName := fmt.Sprintf("test-%s", randomString(8))

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create with empty processors
			{
				Config: providerConfig + fmt.Sprintf(`
resource "tsuga_team" "test-team" {
  name = "%s"
  visibility = "public"
}

resource "tsuga_route" "test" {
  name       = "test-route-empty"
  owner      = tsuga_team.test-team.id
  is_enabled = true
  query      = "true"
  processors = []
}
`, teamName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("tsuga_route.test", "name", "test-route-empty"),
					resource.TestCheckResourceAttr("tsuga_route.test", "processors.#", "0"),
				),
			},
			// Update: add a processor
			{
				Config: providerConfig + fmt.Sprintf(`
resource "tsuga_team" "test-team" {
  name = "%s"
  visibility = "public"
}

resource "tsuga_route" "test" {
  name       = "test-route-with-processor"
  owner      = tsuga_team.test-team.id
  is_enabled = true
  query      = "true"
  processors = [
    {
      mapper = {
        id = "mapper-1"
        params = {
          map_level = {
            attribute_name = "level"
          }
        }
      }
    }
  ]
}
`, teamName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("tsuga_route.test", "name", "test-route-with-processor"),
					resource.TestCheckResourceAttr("tsuga_route.test", "processors.#", "1"),
				),
			},
			// Update: back to empty processors
			{
				Config: providerConfig + fmt.Sprintf(`
resource "tsuga_team" "test-team" {
  name = "%s"
  visibility = "public"
}

resource "tsuga_route" "test" {
  name       = "test-route-empty-again"
  owner      = tsuga_team.test-team.id
  is_enabled = true
  query      = "true"
  processors = []
}
`, teamName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("tsuga_route.test", "name", "test-route-empty-again"),
					resource.TestCheckResourceAttr("tsuga_route.test", "processors.#", "0"),
				),
			},
		},
	})
}
