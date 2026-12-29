resource "tsuga_synthetic_test" "checkout" {
  name      = "Checkout API"
  owner     = "abc-123-def"
  type      = "api"
  locations = ["aws:us-east-1", "aws:eu-central-1"]

  tags = [
    { key = "env", value = "production" },
  ]

  scheduling = {
    type     = "interval"
    interval = "5m"
  }

  retry = {
    count       = 1
    interval_ms = 1000
  }

  alert = {
    priority                        = 2
    min_number_of_failing_locations = 1
    number_of_consecutive_failures  = 2
    message                         = "The checkout API fails from at least one location."
  }

  variables = [
    { local = { name = "USER_NAME", value = "synthetic" } },
    # The value of a secret is write-only: Terraform sends it and never stores it.
    { secret = { name = "TOKEN", value = "change-me" } },
  ]

  steps = [
    {
      http = {
        id         = "login"
        name       = "Log in"
        timeout_ms = 5000

        definition = {
          method   = "POST"
          endpoint = "https://example.com/login"
          headers  = { Accept = { value = "application/json" } }
          cookie   = {}
          auth     = { bearer = { token = "{{ TOKEN }}" } }
          body     = { type = "json", value = jsonencode({ user = "{{ USER_NAME }}" }) }
        }

        assertions = [
          { id = "status", source = "status_code", operator = "equal", target = "200" },
          { id = "fast", source = "response_time", operator = "less_than", target = "2000" },
        ]

        outputs = [
          { name = "SESSION", source = "body", parser = { type = "json_path", value = "$.session" } },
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
        }

        assertions = [
          { id = "status", source = "status_code", operator = "equal", target = "200" },
        ]

        outputs = []
      }
    },
  ]
}
