package provider

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func testAccSyntheticTestConfig(suffix, testName, interval string) string {
	return providerConfig + fmt.Sprintf(`
resource "tsuga_team" "test" {
  name       = "test-%[1]s"
  visibility = "public"
}

resource "tsuga_synthetic_variable" "base_url" {
  name  = "TF_ACC_URL_%[4]s"
  owner = tsuga_team.test.id
  value = "https://example.com"
}

resource "tsuga_synthetic_secret" "token" {
  name  = "TF_ACC_TOKEN_%[4]s"
  owner = tsuga_team.test.id
  value = "s3cret"
}

resource "tsuga_synthetic_test" "test" {
  name      = %[2]q
  owner     = tsuga_team.test.id
  type      = "api"
  locations = ["aws:us-east-1"]

  scheduling = { type = "interval", interval = %[3]q }
  retry      = { count = 0, interval_ms = 0 }
  alert      = { priority = 3, min_number_of_failing_locations = 1, number_of_consecutive_failures = 2 }

  variables = [
    { local = { name = "USER_NAME", value = "synthetic" } },
    { secret = { name = "PASSWORD", value = "hunter2" } },
    { global = { name = "TOKEN", ref_id = tsuga_synthetic_secret.token.id } },
    { global = { name = "BASE_URL", ref_id = tsuga_synthetic_variable.base_url.id } },
  ]

  steps = [
    {
      http = {
        id         = "login"
        timeout_ms = 5000

        definition = {
          method   = "POST"
          endpoint = "https://example.com/login"
          headers  = { Accept = { value = "application/json" } }
          cookie   = {}
          auth     = { basic = { username = "{{ USER_NAME }}", password = "{{ PASSWORD }}" } }
          body     = { type = "json", value = "{}" }
        }

        assertions = [{ id = "status", source = "status_code", operator = "equal", target = "200" }]
        outputs = [
          { name = "SESSION", source = "body", parser = { type = "json_path", value = "$.session" } },
          { name = "DURATION", source = "response_time" },
        ]
      }
    },
    {
      http = {
        id         = "cart"
        timeout_ms = 5000

        definition = {
          method   = "GET"
          endpoint = "https://example.com/cart"
          headers  = {}
          cookie   = { session = { value = "{{ SESSION }}" } }
          auth     = { bearer = { token = "{{ TOKEN }}" } }
        }

        assertions = []
        outputs    = []
      }
    },
  ]
}
`, suffix, testName, interval, strings.ToUpper(suffix))
}

func TestAccSyntheticTestResource(t *testing.T) {
	suffix := randomString(8)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccSyntheticTestConfig(suffix, "test-"+suffix, "5m"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("tsuga_synthetic_test.test", "id"),
					resource.TestCheckResourceAttr("tsuga_synthetic_test.test", "scheduling.interval", "5m"),
					resource.TestCheckResourceAttr("tsuga_synthetic_test.test", "variables.0.local.value", "synthetic"),
					resource.TestCheckResourceAttr("tsuga_synthetic_test.test", "variables.1.secret.name", "PASSWORD"),
					resource.TestCheckNoResourceAttr("tsuga_synthetic_test.test", "variables.1.secret.value"),
					resource.TestCheckResourceAttr("tsuga_synthetic_variable.base_url", "value", "https://example.com"),
					resource.TestCheckNoResourceAttr("tsuga_synthetic_secret.token", "value"),
					resource.TestCheckResourceAttr("tsuga_synthetic_test.test", "steps.0.http.outputs.0.parser.type", "json_path"),
					resource.TestCheckResourceAttr("tsuga_synthetic_test.test", "tags.#", "0"),
				),
			},
			{
				Config: testAccSyntheticTestConfig(suffix, "test-"+suffix+"-renamed", "10m"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("tsuga_synthetic_test.test", "variables.0.local.value", "synthetic"),
					resource.TestCheckResourceAttr("tsuga_synthetic_test.test", "variables.1.secret.name", "PASSWORD"),
					resource.TestCheckNoResourceAttr("tsuga_synthetic_test.test", "variables.1.secret.value"),
					resource.TestCheckResourceAttr("tsuga_synthetic_variable.base_url", "value", "https://example.com"),
					resource.TestCheckNoResourceAttr("tsuga_synthetic_secret.token", "value"),
					resource.TestCheckResourceAttr("tsuga_synthetic_test.test", "name", "test-"+suffix+"-renamed"),
					resource.TestCheckResourceAttr("tsuga_synthetic_test.test", "scheduling.interval", "10m"),
				),
			},
		},
	})
}
