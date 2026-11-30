package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccMonitorResource(t *testing.T) {
	teamName := fmt.Sprintf("test-%s", randomString(10))

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providerConfig + fmt.Sprintf(`
resource "tsuga_team" "test-team" {
  name = "%s"
  visibility = "public"
}

resource "tsuga_monitor" "test" {
  name        = "test-monitor"
  owner       = tsuga_team.test-team.id
  priority    = 3
  permissions = "all"
  message     = "Test monitor message"

  configuration = {
    metric = {
      conditions = [{
        formula   = "q1"
        operator  = "greater_than"
        threshold = 10.0
      }]
      no_data_behavior        = "alert"
      timeframe               = 5
      consecutive_windows     = 3
      group_by_fields = [{
        fields = ["service"]
        limit  = 10
      }]
      aggregation_alert_logic = "each"
      queries = [{
        filter = "service:api"
        aggregate = {
          sum = {
            field = "duration"
          }
        }
        functions = [
          {
            last = {}
          },
          {
            time_offset = {
              seconds = 3600
            }
          }
        ]
      }]
    }
  }
}
`, teamName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("tsuga_monitor.test", "name", "test-monitor"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "priority", "3"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "permissions", "all"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "message", "Test monitor message"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.metric.conditions.#", "1"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.metric.conditions.0.formula", "q1"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.metric.conditions.0.operator", "greater_than"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.metric.conditions.0.threshold", "10"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.metric.timeframe", "5"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.metric.consecutive_windows", "3"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.metric.queries.#", "1"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.metric.queries.0.functions.#", "2"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.metric.queries.0.functions.1.time_offset.seconds", "3600"),
				),
			},
			{
				Config: providerConfig + fmt.Sprintf(`
resource "tsuga_team" "test-team" {
  name = "%s"
  visibility = "public"
}

resource "tsuga_monitor" "test" {
  name        = "test-monitor-updated"
  owner       = tsuga_team.test-team.id
  priority    = 4
  permissions = "owning-team-only"
  message     = "Updated monitor message"

  configuration = {
    log = {
      conditions = [{
        formula   = "q1 + q2"
        operator  = "less_than"
        threshold = 5.0
      }]
      no_data_behavior        = "resolve"
      timeframe               = 10
      group_by_fields = [{
        fields = ["service", "env"]
        limit  = 10
      }]
      aggregation_alert_logic = "each"
      queries = [
        {
          filter = "service:web"
          aggregate = {
            count = {}
          }
        },
        {
          filter = "env:prod"
          aggregate = {
            unique_count = {
              field = "user"
            }
          }
        }
      ]
    }
  }
}
`, teamName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("tsuga_monitor.test", "name", "test-monitor-updated"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "priority", "4"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "permissions", "owning-team-only"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "message", "Updated monitor message"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.log.conditions.#", "1"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.log.conditions.0.formula", "q1 + q2"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.log.conditions.0.operator", "less_than"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.log.conditions.0.threshold", "5"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.log.timeframe", "10"),
					resource.TestCheckNoResourceAttr("tsuga_monitor.test", "configuration.log.consecutive_windows"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.log.queries.#", "2"),
				),
			},
		},
	})
}

func TestAccMonitorResource_WithTags(t *testing.T) {
	teamName := fmt.Sprintf("test-%s", randomString(10))

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providerConfig + fmt.Sprintf(`
resource "tsuga_team" "test-team" {
  name = "%s"
  visibility = "public"
}

resource "tsuga_monitor" "test" {
  name        = "test-monitor-with-tags"
  owner       = tsuga_team.test-team.id
  priority    = 3
  permissions = "all"

  tags = [
    {
      key   = "environment"
      value = "test"
    },
    {
      key   = "team"
      value = "platform"
    }
  ]

  configuration = {
    metric = {
      conditions = [{
        formula   = "q1"
        operator  = "greater_than"
        threshold = 10.0
      }]
      no_data_behavior        = "alert"
      timeframe               = 5
      group_by_fields         = []
      aggregation_alert_logic = "no_aggregation"
      queries = [{
        name   = "q1"
        filter = "service:api"
        aggregate = {
          sum = {
            field = "duration"
          }
        }
      }]
    }
  }
}
`, teamName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("tsuga_monitor.test", "tags.#", "2"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "tags.0.key", "environment"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "tags.0.value", "test"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "tags.1.key", "team"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "tags.1.value", "platform"),
				),
			},
		},
	})
}

func TestAccMonitorResource_WithDashboardId(t *testing.T) {
	teamName := fmt.Sprintf("test-%s", randomString(10))

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providerConfig + fmt.Sprintf(`
resource "tsuga_team" "test-team" {
  name = "%s"
  visibility = "public"
}

resource "tsuga_dashboard" "test-dashboard" {
  name  = "test-dashboard"
  owner = tsuga_team.test-team.id
  graphs = [{
    id   = "graph-1"
    name = "Graph One"
    visualization = {
      note = {
        note = "hello world"
      }
    }
  }]
}

resource "tsuga_monitor" "test" {
  name         = "test-monitor-with-dashboard"
  owner        = tsuga_team.test-team.id
  priority     = 3
  permissions  = "all"
  dashboard_id = tsuga_dashboard.test-dashboard.id

  configuration = {
    metric = {
      conditions = [{
        formula   = "q1"
        operator  = "greater_than"
        threshold = 10.0
      }]
      no_data_behavior        = "alert"
      timeframe               = 5
      group_by_fields         = []
      aggregation_alert_logic = "no_aggregation"
      queries = [{
        name   = "q1"
        filter = "service:api"
        aggregate = {
          sum = {
            field = "duration"
          }
        }
      }]
    }
  }
}
`, teamName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("tsuga_monitor.test", "dashboard_id"),
				),
			},
		},
	})
}

func TestAccMonitorResource_WithFolderId(t *testing.T) {
	teamName := fmt.Sprintf("test-%s", randomString(10))

	config := func(folderAttribute string) string {
		return providerConfig + fmt.Sprintf(`
resource "tsuga_team" "test-team" {
  name = "%s"
  visibility = "public"
}

resource "tsuga_monitor_folder" "test-folder" {
  name  = "test-monitor-folder"
  owner = tsuga_team.test-team.id
}

resource "tsuga_monitor" "test" {
  name        = "test-monitor-in-folder"
  owner       = tsuga_team.test-team.id
  priority    = 3
  permissions = "all"
  %s

  configuration = {
    metric = {
      conditions = [{
        formula   = "q1"
        operator  = "greater_than"
        threshold = 10.0
      }]
      no_data_behavior        = "alert"
      timeframe               = 5
      group_by_fields         = []
      aggregation_alert_logic = "no_aggregation"
      queries = [{
        name   = "q1"
        filter = "service:api"
        aggregate = {
          sum = {
            field = "duration"
          }
        }
      }]
    }
  }
}
`, teamName, folderAttribute)
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// File the monitor into the folder
			{
				Config: config("folder_id = tsuga_monitor_folder.test-folder.id"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(
						"tsuga_monitor.test", "folder_id",
						"tsuga_monitor_folder.test-folder", "id",
					),
				),
			},
			// Dropping folder_id moves the monitor out of the folder
			{
				Config: config(""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr("tsuga_monitor.test", "folder_id"),
				),
			},
		},
	})
}

func TestAccMonitorResource_AnomalyMetric(t *testing.T) {
	teamName := fmt.Sprintf("test-%s", randomString(10))

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providerConfig + fmt.Sprintf(`
resource "tsuga_team" "test-team" {
  name = "%s"
  visibility = "public"
}

resource "tsuga_monitor" "test" {
  name        = "test-anomaly-metric-monitor"
  owner       = tsuga_team.test-team.id
  priority    = 3
  permissions = "all"
  message     = "Anomaly metric monitor message"

  configuration = {
    anomaly_metric = {
      condition = {
        formula = "q1"
      }
      no_data_behavior        = "alert"
      timeframe               = 5
      group_by_fields = [{
        fields = ["service"]
        limit  = 10
      }]
      aggregation_alert_logic = "each"
      queries = [{
        filter = "service:api"
        aggregate = {
          sum = {
            field = "duration"
          }
        }
      }]
    }
  }
}
`, teamName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("tsuga_monitor.test", "name", "test-anomaly-metric-monitor"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "priority", "3"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "permissions", "all"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "message", "Anomaly metric monitor message"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.anomaly_metric.condition.formula", "q1"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.anomaly_metric.timeframe", "5"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.anomaly_metric.queries.#", "1"),
				),
			},
			{
				Config: providerConfig + fmt.Sprintf(`
resource "tsuga_team" "test-team" {
  name = "%s"
  visibility = "public"
}

resource "tsuga_monitor" "test" {
  name        = "test-anomaly-metric-monitor-updated"
  owner       = tsuga_team.test-team.id
  priority    = 4
  permissions = "owning-team-only"
  message     = "Updated anomaly metric monitor message"

  configuration = {
    anomaly_metric = {
      condition = {
        formula = "q1 + q2"
      }
      no_data_behavior        = "resolve"
      timeframe               = 10
      group_by_fields = [{
        fields = ["service", "env"]
        limit  = 5
      }]
      aggregation_alert_logic = "each"
      queries = [
        {
          filter = "service:web"
          aggregate = {
            count = {}
          }
        },
        {
          filter = "env:prod"
          aggregate = {
            average = {
              field = "latency"
            }
          }
        }
      ]
    }
  }
}
`, teamName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("tsuga_monitor.test", "name", "test-anomaly-metric-monitor-updated"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "priority", "4"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "permissions", "owning-team-only"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.anomaly_metric.condition.formula", "q1 + q2"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.anomaly_metric.timeframe", "10"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.anomaly_metric.queries.#", "2"),
				),
			},
		},
	})
}

func TestAccMonitorResource_AnomalyLog(t *testing.T) {
	teamName := fmt.Sprintf("test-%s", randomString(10))

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providerConfig + fmt.Sprintf(`
resource "tsuga_team" "test-team" {
  name = "%s"
  visibility = "public"
}

resource "tsuga_monitor" "test" {
  name        = "test-anomaly-log-monitor"
  owner       = tsuga_team.test-team.id
  priority    = 2
  permissions = "all"
  message     = "Anomaly log monitor message"

  configuration = {
    anomaly_log = {
      condition = {
        formula = "q1"
      }
      no_data_behavior        = "keep_last_status"
      timeframe               = 15
      group_by_fields = [{
        fields = ["host"]
        limit  = 20
      }]
      aggregation_alert_logic = "each"
      queries = [{
        filter = "level:error"
        aggregate = {
          count = {}
        }
      }]
    }
  }
}
`, teamName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("tsuga_monitor.test", "name", "test-anomaly-log-monitor"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "priority", "2"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "permissions", "all"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "message", "Anomaly log monitor message"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.anomaly_log.condition.formula", "q1"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.anomaly_log.timeframe", "15"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.anomaly_log.no_data_behavior", "keep_last_status"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.anomaly_log.queries.#", "1"),
				),
			},
			{
				Config: providerConfig + fmt.Sprintf(`
resource "tsuga_team" "test-team" {
  name = "%s"
  visibility = "public"
}

resource "tsuga_monitor" "test" {
  name        = "test-anomaly-log-monitor-updated"
  owner       = tsuga_team.test-team.id
  priority    = 1
  permissions = "owning-team-and-public"
  message     = "Updated anomaly log monitor message"

  configuration = {
    anomaly_log = {
      condition = {
        formula = "q1 - q2"
      }
      no_data_behavior        = "alert"
      timeframe               = 30
      group_by_fields = []
      aggregation_alert_logic = "no_aggregation"
      queries = [
        {
          filter = "level:error"
          aggregate = {
            count = {}
          }
        },
        {
          filter = "level:warn"
          aggregate = {
            count = {}
          }
        }
      ]
    }
  }
}
`, teamName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("tsuga_monitor.test", "name", "test-anomaly-log-monitor-updated"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "priority", "1"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "permissions", "owning-team-and-public"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.anomaly_log.condition.formula", "q1 - q2"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.anomaly_log.timeframe", "30"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.anomaly_log.aggregation_alert_logic", "no_aggregation"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.anomaly_log.queries.#", "2"),
				),
			},
		},
	})
}

func TestAccMonitorResource_Rum(t *testing.T) {
	teamName := fmt.Sprintf("test-%s", randomString(10))

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providerConfig + fmt.Sprintf(`
resource "tsuga_team" "test-team" {
  name = "%s"
  visibility = "public"
}

resource "tsuga_monitor" "test" {
  name        = "test-rum-monitor"
  owner       = tsuga_team.test-team.id
  priority    = 3
  permissions = "all"
  message     = "RUM monitor message"

  configuration = {
    rum = {
      conditions = [{
        formula   = "q1"
        operator  = "greater_than"
        threshold = 0
      }]
      no_data_behavior        = "resolve"
      timeframe               = 5
      consecutive_windows     = 2
      group_by_fields = [{
        fields = ["exceptions.view.name"]
        limit  = 10
      }]
      aggregation_alert_logic = "each"
      queries = [{
        filter = "exceptions.context.app.name:tsuga-ui AND exceptions.exception.message:*\"WASM ERROR\"*"
        aggregate = {
          count = {}
        }
      }]
    }
  }
}
`, teamName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("tsuga_monitor.test", "name", "test-rum-monitor"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.rum.conditions.#", "1"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.rum.conditions.0.operator", "greater_than"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.rum.timeframe", "5"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.rum.consecutive_windows", "2"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.rum.group_by_fields.0.fields.0", "exceptions.view.name"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.rum.queries.#", "1"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.rum.queries.0.filter", "exceptions.context.app.name:tsuga-ui AND exceptions.exception.message:*\"WASM ERROR\"*"),
				),
			},
			{
				Config: providerConfig + fmt.Sprintf(`
resource "tsuga_team" "test-team" {
  name = "%s"
  visibility = "public"
}

resource "tsuga_monitor" "test" {
  name        = "test-anomaly-rum-monitor"
  owner       = tsuga_team.test-team.id
  priority    = 2
  permissions = "all"
  message     = "Anomaly RUM monitor message"

  configuration = {
    anomaly_rum = {
      condition = {
        formula = "q1"
      }
      no_data_behavior        = "keep_last_status"
      timeframe               = 15
      group_by_fields         = []
      aggregation_alert_logic = "no_aggregation"
      queries = [{
        filter = "exceptions.context.app.name:tsuga-ui"
        aggregate = {
          count = {}
        }
      }]
    }
  }
}
`, teamName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("tsuga_monitor.test", "name", "test-anomaly-rum-monitor"),
					resource.TestCheckNoResourceAttr("tsuga_monitor.test", "configuration.rum.timeframe"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.anomaly_rum.condition.formula", "q1"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.anomaly_rum.timeframe", "15"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.anomaly_rum.queries.#", "1"),
				),
			},
		},
	})
}

func TestAccMonitorResource_Promql(t *testing.T) {
	teamName := fmt.Sprintf("test-%s", randomString(10))
	config := func(query, consecutiveWindows string) string {
		return providerConfig + fmt.Sprintf(`
resource "tsuga_team" "test-team" {
  name = "%s"
  visibility = "public"
}

resource "tsuga_monitor" "test" {
  name        = "test-promql-monitor"
  owner       = tsuga_team.test-team.id
  priority    = 3
  permissions = "all"

  configuration = {
    promql = {
      query = %q
      conditions = [{
        formula   = "q1"
        operator  = "greater_than"
        threshold = 0
      }]
      no_data_behavior = "resolve"
      %s
    }
  }
}
`, teamName, query, consecutiveWindows)
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config("sum(rate({\"traces.span.metrics.calls\"}[5m]))", ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.promql.query", "sum(rate({\"traces.span.metrics.calls\"}[5m]))"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.promql.timeframe", "5"),
					resource.TestCheckNoResourceAttr("tsuga_monitor.test", "configuration.promql.consecutive_windows"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.promql.conditions.0.formula", "q1"),
				),
			},
			{
				ResourceName:      "tsuga_monitor.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: config("sum(rate({\"traces.span.metrics.calls\"}[10m]))", "consecutive_windows = 2"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.promql.query", "sum(rate({\"traces.span.metrics.calls\"}[10m]))"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.promql.timeframe", "10"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.promql.consecutive_windows", "2"),
				),
			},
		},
	})
}

func TestAccMonitorResource_CertificateExpiry(t *testing.T) {
	teamName := fmt.Sprintf("test-%s", randomString(10))

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providerConfig + fmt.Sprintf(`
resource "tsuga_team" "test-team" {
  name = "%s"
  visibility = "public"
}

resource "tsuga_monitor" "test" {
  name        = "test-certificate-expiry-monitor"
  owner       = tsuga_team.test-team.id
  priority    = 2
  permissions = "all"
  message     = "Certificate expiry monitor"

  configuration = {
    certificate_expiry = {
      warn_before_in_days   = 30
      cloud_accounts        = ["aws-account-1"]
      aggregation_alert_logic = "each"
      no_data_behavior      = "resolve"
    }
  }
}
`, teamName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("tsuga_monitor.test", "name", "test-certificate-expiry-monitor"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "priority", "2"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "permissions", "all"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.certificate_expiry.warn_before_in_days", "30"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.certificate_expiry.cloud_accounts.#", "1"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.certificate_expiry.cloud_accounts.0", "aws-account-1"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.certificate_expiry.aggregation_alert_logic", "each"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.certificate_expiry.no_data_behavior", "resolve"),
				),
			},
			{
				Config: providerConfig + fmt.Sprintf(`
resource "tsuga_team" "test-team" {
  name = "%s"
  visibility = "public"
}

resource "tsuga_monitor" "test" {
  name        = "test-certificate-expiry-monitor-updated"
  owner       = tsuga_team.test-team.id
  priority    = 5
  permissions = "owning-team-only"
  message     = "Certificate expiry monitor updated"

  configuration = {
    certificate_expiry = {
      warn_before_in_days   = 14
      cloud_accounts        = ["aws-account-1", "gcp-account-2"]
      aggregation_alert_logic = "each"
      no_data_behavior      = "resolve"
    }
  }
}
`, teamName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("tsuga_monitor.test", "name", "test-certificate-expiry-monitor-updated"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "priority", "5"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "permissions", "owning-team-only"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.certificate_expiry.warn_before_in_days", "14"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.certificate_expiry.cloud_accounts.#", "2"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.certificate_expiry.cloud_accounts.0", "aws-account-1"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.certificate_expiry.cloud_accounts.1", "gcp-account-2"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.certificate_expiry.aggregation_alert_logic", "each"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.certificate_expiry.no_data_behavior", "resolve"),
				),
			},
		},
	})
}

func TestAccMonitorResource_LogErrorPattern(t *testing.T) {
	teamName := fmt.Sprintf("test-%s", randomString(10))

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providerConfig + fmt.Sprintf(`
resource "tsuga_team" "test-team" {
  name       = "%s"
  visibility = "public"
}

resource "tsuga_monitor" "test" {
  name        = "test-log-error-pattern-monitor"
  owner       = tsuga_team.test-team.id
  priority    = 2
  permissions = "all"
  message     = "A new error pattern was detected in the logs"

  configuration = {
    log_error_pattern = {
      aggregation_alert_logic = "each"
      no_data_behavior        = "keep_last_status"
      filter = {
        team_ids = [tsuga_team.test-team.id]
        env      = "production"
        services = ["api-gateway"]
      }
    }
  }
}
`, teamName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("tsuga_monitor.test", "name", "test-log-error-pattern-monitor"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "priority", "2"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "permissions", "all"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "message", "A new error pattern was detected in the logs"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.log_error_pattern.aggregation_alert_logic", "each"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.log_error_pattern.no_data_behavior", "keep_last_status"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.log_error_pattern.filter.env", "production"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.log_error_pattern.filter.services.#", "1"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.log_error_pattern.filter.team_ids.#", "1"),
				),
			},
			{
				Config: providerConfig + fmt.Sprintf(`
resource "tsuga_team" "test-team" {
  name       = "%s"
  visibility = "public"
}

resource "tsuga_monitor" "test" {
  name        = "test-log-error-pattern-monitor-updated"
  owner       = tsuga_team.test-team.id
  priority    = 3
  permissions = "owning-team-and-public"
  message     = "Updated log error pattern monitor"

  configuration = {
    log_error_pattern = {
      aggregation_alert_logic = "each"
      no_data_behavior        = "keep_last_status"
      filter = {
        team_ids = [tsuga_team.test-team.id]
        env      = "staging"
      }
    }
  }
}
`, teamName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("tsuga_monitor.test", "name", "test-log-error-pattern-monitor-updated"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "priority", "3"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "permissions", "owning-team-and-public"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.log_error_pattern.filter.env", "staging"),
					resource.TestCheckResourceAttr("tsuga_monitor.test", "configuration.log_error_pattern.filter.team_ids.#", "1"),
				),
			},
		},
	})
}
