resource "tsuga_sensitive_data_scanner_rule" "clojars_api_token" {
  key = "clojars_api_token"

  logs = {
    is_enabled = true
    config = {
      partial_redact = {
        subtype     = "leave-prefix"
        mask_length = 4
      }
    }
  }

  spans = {
    is_enabled = true
    config = {
      full_redact = {
        placeholder = "[REDACTED CLOJARS TOKEN]"
      }
    }
  }
}
