resource "tsuga_monitor_folder" "production" {
  name  = "Production"
  owner = "abc-123-def"
}

resource "tsuga_monitor" "monitor" {
  name        = "No logs"
  owner       = "abc-123-def"
  permissions = "all"
  priority    = 1
  cluster_ids = []
  folder_id   = tsuga_monitor_folder.production.id
  configuration = {
    log = {
      queries = [
        {
          filter = "context.env:prod"
          aggregate = {
            count = {}
          }
        }
      ]
      conditions = [{
        formula   = "q1"
        operator  = "equal"
        threshold = 0
      }]
      timeframe = 10,
      group_by_fields = [{
        fields = ["context.env"]
        limit  = 10
      }]
      no_data_behavior        = "alert"
      aggregation_alert_logic = "each"
      links = [
        {
          logs = {
            label = "Production logs"
            query = "context.env:prod"
          }
        },
        {
          url = {
            label = "Runbook"
            url   = "https://example.com/runbooks/no-logs"
          }
        },
      ]
    }
  }
}

resource "tsuga_monitor" "rum_errors" {
  name        = "Frontend exceptions"
  owner       = "abc-123-def"
  permissions = "all"
  priority    = 3
  configuration = {
    rum = {
      queries = [
        {
          filter = "exceptions.context.app.name:web-app AND exceptions.context.env:production"
          aggregate = {
            count = {}
          }
        }
      ]
      conditions = [{
        formula   = "q1"
        operator  = "greater_than"
        threshold = 0
      }]
      timeframe = 5
      group_by_fields = [{
        fields = ["exceptions.view.name"]
        limit  = 10
      }]
      no_data_behavior        = "resolve"
      aggregation_alert_logic = "each"
    }
  }
}

resource "tsuga_monitor" "promql_error_rate" {
  name        = "Server error rate per service"
  owner       = "abc-123-def"
  permissions = "all"
  priority    = 2
  configuration = {
    promql = {
      query = "sum by (\"context.service.name\") (rate({\"traces.span.metrics.calls\", \"span.kind\"=~\"server|SPAN_KIND_SERVER\", \"status.code\"=~\"error|STATUS_CODE_ERROR\"}[5m]))"
      conditions = [{
        operator  = "greater_than"
        threshold = 1
      }]
      no_data_behavior = "resolve"
    }
  }
}

resource "tsuga_monitor" "log_error_pattern" {
  name        = "New Error Pattern Detector"
  owner       = "abc-123-def"
  permissions = "all"
  priority    = 2
  message     = "A new error pattern was detected in the logs."

  configuration = {
    log_error_pattern = {
      aggregation_alert_logic = "each"
      no_data_behavior        = "keep_last_status"
      filter = {
        team_ids = ["abc-123-def"]
        env      = "production"
        services = ["api-gateway"]
      }
    }
  }
}

resource "tsuga_monitor" "certificate_expiry_monitor" {
  name        = "Certificate expiry warning"
  owner       = "abc-123-def"
  permissions = "all"
  priority    = 1
  configuration = {
    certificate_expiry = {
      warn_before_in_days     = 30
      cloud_accounts          = ["aws-prod", "gcp-shared"]
      aggregation_alert_logic = "each"
      no_data_behavior        = "resolve"
    }
  }
}

resource "tsuga_monitor" "log_error_pattern_increase" {
  name        = "Error pattern increase"
  owner       = "abc-123-def"
  permissions = "all"
  priority    = 2

  configuration = {
    log_error_pattern_increase = {
      aggregation_alert_logic = "each"
      no_data_behavior        = "resolve"
      filter = {
        team_ids = ["abc-123-def"]
        env      = "production"
      }
    }
  }
}

resource "tsuga_monitor" "faulty_deployment" {
  name        = "Faulty deployment"
  owner       = "abc-123-def"
  permissions = "all"
  priority    = 1

  configuration = {
    faulty_deployment = {
      aggregation_alert_logic = "each"
      filter = {
        services = ["api-gateway"]
        envs     = ["production"]
      }
    }
  }
}

resource "tsuga_monitor" "k8s_faulty_deployment" {
  name        = "Faulty Kubernetes deployment"
  owner       = "abc-123-def"
  permissions = "all"
  priority    = 1

  configuration = {
    k8s_faulty_deployment = {
      aggregation_alert_logic = "each"
      filter = {
        namespaces     = ["production"]
        workload_types = ["replicaSet", "statefulSet"]
      }
    }
  }
}
