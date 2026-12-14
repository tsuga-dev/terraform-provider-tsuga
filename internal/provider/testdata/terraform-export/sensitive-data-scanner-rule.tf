resource "tsuga_sensitive_data_scanner_rule" "sensitive_data_scanner_rule" {
  key = "email"
  logs = {
    config = {
      partial_redact = {
        mask_length = 4
        subtype     = "leave-suffix"
      }
    }
    is_enabled = true
  }
  spans = {
    config = {
      no_action = {}
    }
    is_enabled = false
  }
}

import {
  to = tsuga_sensitive_data_scanner_rule.sensitive_data_scanner_rule
  id = "email"
}
