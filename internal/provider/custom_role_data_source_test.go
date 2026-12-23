package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// Roles are often created outside of Terraform: a SAML configuration needs the id of one its author knows by name.
func TestAccCustomRoleDataSourceLookupByName(t *testing.T) {
	roleName := fmt.Sprintf("test-%s", randomString(10))
	role := fmt.Sprintf(`
resource "tsuga_custom_role" "test" {
  name       = "%s"
  team_scope = { type = "all" }
  assets     = { team = "read", dashboard = "write" }
  telemetry  = ["log"]
}
`, roleName)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providerConfig + role + `
data "tsuga_custom_role" "by_name" {
  name       = tsuga_custom_role.test.name
  depends_on = [tsuga_custom_role.test]
}

data "tsuga_custom_role" "by_id" {
  id = tsuga_custom_role.test.id
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.tsuga_custom_role.by_name", "id", "tsuga_custom_role.test", "id"),
					resource.TestCheckResourceAttr("data.tsuga_custom_role.by_name", "assets.%", "2"),
					resource.TestCheckResourceAttr("data.tsuga_custom_role.by_name", "assets.dashboard", "write"),
					resource.TestCheckResourceAttr("data.tsuga_custom_role.by_id", "name", roleName),
				),
			},
			{
				Config: providerConfig + role + fmt.Sprintf(`
data "tsuga_custom_role" "missing" {
  name = "%s-missing"
}
`, roleName),
				ExpectError: regexp.MustCompile(`No custom_role was found`),
			},
		},
	})
}
