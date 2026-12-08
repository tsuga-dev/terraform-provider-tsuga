package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccSpanRouteResource(t *testing.T) {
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

resource "tsuga_span_route" "test" {
  name       = "test-span-route"
  owner      = tsuga_team.test-team.id
  is_enabled = true
  query      = "*"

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
    }
  ]
}
`, teamName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("tsuga_span_route.test", "name", "test-span-route"),
					resource.TestCheckResourceAttr("tsuga_span_route.test", "is_enabled", "true"),
					resource.TestCheckResourceAttr("tsuga_span_route.test", "processors.#", "1"),
				),
			},
			{
				Config: providerConfig + fmt.Sprintf(`
resource "tsuga_team" "test-team" {
  name = "%s"
  visibility = "public"
}

resource "tsuga_span_route" "test" {
  name       = "test-span-route-updated"
  owner      = tsuga_team.test-team.id
  is_enabled = false
  query      = "*"

  processors = []
}
`, teamName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("tsuga_span_route.test", "name", "test-span-route-updated"),
					resource.TestCheckResourceAttr("tsuga_span_route.test", "is_enabled", "false"),
					resource.TestCheckResourceAttr("tsuga_span_route.test", "processors.#", "0"),
				),
			},
		},
	})
}
