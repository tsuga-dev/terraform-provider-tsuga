resource "tsuga_synthetic_test" "synthetic_test" {
  alert = {
    message                         = "Checkout is down"
    min_number_of_failing_locations = 1
    number_of_consecutive_failures  = 3
    priority                        = 2
  }
  locations = ["aws:us-east-1", "aws:eu-central-1"]
  name      = "Checkout"
  owner     = "team-1"
  retry = {
    count       = 1
    interval_ms = 500
  }
  scheduling = {
    interval = "5m"
    type     = "interval"
  }
  steps = [{
    http = {
      assertions = [{
        id       = "status"
        operator = "equal"
        source   = "status_code"
        target   = "200"
      }]
      definition = {
        auth = {
          oauth2_client_credentials = {
            client_id     = "client"
            client_secret = "{{ TOKEN }}"
            token_url     = "https://example.com/token"
          }
        }
        body = {
          type  = "json"
          value = "{}"
        }
        cookie   = {}
        endpoint = "https://example.com/login"
        headers = {
          "Accept" = {
            value = "application/json"
          }
        }
        method = "POST"
      }
      id   = "login"
      name = "Log in"
      outputs = [{
        name = "SESSION"
        parser = {
          type  = "json_path"
          value = "$.session"
        }
        source = "body"
        }, {
        name = "REQUEST_ID"
        parser = {
          type = "raw"
        }
        property = "x-request-id"
        source   = "header"
        }, {
        name   = "DURATION"
        source = "response_time"
      }]
      retry = {
        count       = 2
        interval_ms = 100
      }
      timeout_ms = 5000
    }
    }, {
    http = {
      assertions = []
      definition = {
        auth = {
          api_key = {
            key   = "x-api-key"
            value = "{{ TOKEN }}"
          }
        }
        cookie = {
          "session" = {
            value = "{{ SESSION }}"
          }
        }
        endpoint = "https://example.com/cart"
        headers  = {}
        method   = "GET"
      }
      id         = "cart"
      outputs    = []
      timeout_ms = 1000
    }
  }]
  tags = [{
    key   = "env"
    value = "prod"
  }]
  type = "api"
  variables = [{
    local = {
      name  = "USER_NAME"
      value = "synthetic"
    }
    }, {
    secret = {
      name  = "PASSWORD"
      value = var.tsuga_synthetic_test_synthetic_test_input_1
    }
    }, {
    global = {
      name   = "TOKEN"
      ref_id = "variable-1"
    }
  }]
}

variable "tsuga_synthetic_test_synthetic_test_input_1" {
  type        = string
  description = "Supply variables.1.secret.value for the exported resource."
  nullable    = false
  sensitive   = true
}

import {
  to = tsuga_synthetic_test.synthetic_test
  id = "test-1"
}
