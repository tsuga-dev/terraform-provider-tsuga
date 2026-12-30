# Changelog

All notable changes to the Tsuga Terraform provider are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [4.10.2] - 2026-12-30

### Changed

- Upgraded `github.com/oapi-codegen/runtime` from `v1.10.0` to `v1.10.1`.

## [4.10.1] - 2026-12-29

### Changed

- Dropped the read-only `created_at`, `updated_at` and `monitor_status` of the synthetic resources and data sources

## [4.10.0] - 2026-12-29

### Added

- Added `tsuga_synthetic_test` resource
- Added `tsuga_synthetic_variable` and `tsuga_synthetic_secret` resources

## [4.9.1] - 2026-12-28

### Fixed

- `tsuga_external_datastore_connection`: `connection_params.sql_server.password` is sensitive and write-only, as the secrets of the other database types are.

## [4.9.0] - 2026-12-23

### Added

- Data sources that read one object, by `id` or by its exact `name`. A name that matches no object, or several, is an error:
  - `tsuga_adaptive_notification_rule`
  - `tsuga_custom_role`
  - `tsuga_external_datastore_connection`
  - `tsuga_ingestion_api_key`
  - `tsuga_metric_route`
  - `tsuga_notification_integration`
  - `tsuga_notification_rule`
  - `tsuga_notification_silence`
  - `tsuga_operation_api_key`
  - `tsuga_route`
  - `tsuga_rum_public_token`
  - `tsuga_rum_route`
  - `tsuga_span_route`
  - `tsuga_tag_policy`
- Data sources that read one object by its `id` (`service_id` for `tsuga_service`, `key` for `tsuga_sensitive_data_scanner_rule`):
  - `tsuga_cloud_account`
  - `tsuga_custom_usage_tag`
  - `tsuga_dashboard`
  - `tsuga_dashboard_folder`
  - `tsuga_monitor`
  - `tsuga_monitor_folder`
  - `tsuga_retention_policy`
  - `tsuga_saml_config`
  - `tsuga_sensitive_data_scanner_rule`
  - `tsuga_service`
  - `tsuga_slo`
- Data sources that read a list. A list reads every page unless `limit` or `offset` is set, and its other optional arguments are filters:
  - `tsuga_adaptive_notification_rules`
  - `tsuga_allowed_domains`
  - `tsuga_cloud_accounts`
  - `tsuga_clusters`
  - `tsuga_custom_roles`
  - `tsuga_custom_usage_tags`
  - `tsuga_data_deletion_requests`
  - `tsuga_external_datastore_connections`
  - `tsuga_ingestion_api_keys`
  - `tsuga_metric_routes`
  - `tsuga_notification_integrations`
  - `tsuga_notification_rules`
  - `tsuga_notification_silences`
  - `tsuga_operation_api_keys`
  - `tsuga_queues`
  - `tsuga_retention_policies`
  - `tsuga_routes`
  - `tsuga_rum_public_tokens`
  - `tsuga_rum_routes`
  - `tsuga_saml_configs`
  - `tsuga_span_routes`
  - `tsuga_tag_policies`
  - `tsuga_team_memberships`
  - `tsuga_teams`
- List data sources not available, as the API only lists these through POST queries (all but inventory resources can be read one at a time by ID):
  - dashboards
  - folders
  - inventory resources
  - monitors
  - services
  - SLOs

### Changed

- Upgraded `actions/create-github-app-token` from `f418cff` to `acaece7`.

## [4.8.0] - 2026-12-23

### Added

- `tsuga_slo`: `configuration.time.query.queries[].fill`, the value a query takes in a time slice where it returns no data. `zero` evaluates the formula with 0 for that query; `null`, the default, leaves the slice without data so `no_data_behavior` applies. It applies to `count` and `sum` queries only, and for logs, traces and rum, only to those with a `rate`, `per-second`, `per-minute` or `per-hour` function.
- `tsuga_dashboard`: `group_color` on `group` widgets, the group's background color from the note palette. Without it, the group stays the default gray.

### Changed

- Upgraded `actions/create-github-app-token` from `v3.4.0` to `v3.5.0`.
- Upgraded `golangci/golangci-lint-action` from `v9` to `v10.0.0`.
- Upgraded `golangci/golangci-lint-action` from `v9.3.0` to `v10.0.0`.
- `tsuga_slo`: event SLO queries in `good_query` and `total_query` accept only `count`, `unique_count` and `sum` aggregates, as the Tsuga API does. A plan with `average`, `min`, `max` or `percentile` there fails.

## [4.7.0] - 2026-12-17

### Added

- `tsuga_external_datastore_connection`, a connection to an external database (BigQuery, PostgreSQL, MySQL or Databricks) that Tsuga queries with SQL; the password and client secret are write-only

## [4.6.1] - 2026-12-17

### Changed

- The provider binary is about 45% smaller (84 MB to 47 MB).

### Fixed

- `tsuga_dashboard`: group widgets can be one row tall, as the API allows for a collapsed group. A plan with one failed with `widget size must be at least 2`.

## [4.6.0] - 2026-12-16

### Added

- `tsuga_notification_integration`: `setting.jira_service_management`, an integration with a Jira Service Management API integration, set by its write-only `api_key`; `api_key_last_chars` holds the key's last characters as the API returns them.
- `tsuga_notification_rule` and `tsuga_adaptive_notification_rule`: a `jira_service_management` destination in `targets` and `fallback_target`, with `integration_id` and an optional `renotify`.
- `tsuga_notification_integration`: `setting.rootly`, an integration with a Rootly Generic Webhook alert source, set by its write-only `token`; `token_last_chars` holds the token's last characters as the API returns them.
- `tsuga_notification_rule` and `tsuga_adaptive_notification_rule`: a `rootly` destination in `targets` and `fallback_target`, with `integration_id` and an optional `renotify`.

## [4.5.0] - 2026-12-15

### Added

- `tsuga_monitor`: `configuration.<type>.links`, the custom links shown on the monitor's alert page (logs, traces, log patterns, metrics, dashboard, service, infrastructure or URL). Terraform manages the links only when `links` is set: without it, the links added in the Tsuga app, or by Tsuga for the `dashboard_id` dashboard, are kept and never show as a change. Removing `links` from the configuration keeps the monitor's links as they are; `links = []` removes them.
- `tsuga_monitor`: when `links` is set, the monitor's dashboard is its first `dashboard` link. A `dashboard_id` set alongside must name that dashboard: the check runs at plan time, or at apply when `dashboard_id` comes from another resource. Without `dashboard_id`, the dashboard follows the links and `dashboard_id` stays unset in Terraform.

### Changed

- `tsuga_monitor`: Terraform stores a monitor's `links` only when the configuration sets them. After upgrading from 4.4.0, the first plan lists as removed the `links` that 4.4.0 stored for a monitor: applying it leaves the monitor's links in Tsuga unchanged, and the next plans show no change.

### Fixed

- `tsuga_monitor`: links are sent with their type and read back in full. With 4.4.0, the Tsuga API rejected creating a monitor with `links`, and updating a monitor that has a dashboard link, such as the one Tsuga adds for `dashboard_id`; a monitor with a URL link failed every plan with "Invalid API response".
- `tsuga_monitor`: a configuration without `dashboard_id` no longer plans to unlink a dashboard set in the Tsuga app.
- `tsuga_monitor`: `functions = []` in a query no longer fails the apply with "Provider produced inconsistent result after apply".

## [4.4.0] - 2026-12-15

### Added

- `tsuga_sensitive_data_scanner_rule`; the rules are a fixed catalog, so creating the resource takes over an existing rule, and destroying it resets the rule to disabled with no action

### Changed

- The experimental `slo_over_time` and `slo_uptime` widgets were removed from `tsuga_dashboard`, because the Tsuga API no longer supports them. Remove them from your configuration, or replace them with the `slo` widget.

## [4.3.2] - 2026-12-11

### Changed

- Updated Terraform to `v1.17.3`

## [4.3.1] - 2026-12-11

### Fixed

- Updated `golang.org/x/net` to `v0.64.0`

## [4.3.0] - 2026-12-10

### Added

- `tsuga_saml_config`; the API's `provider` field is `identity_provider`, as `provider` is a Terraform meta-argument

## [4.2.0] - 2026-12-09

### Added

- `tsuga_dashboard` now supports tabs

## [4.1.0] - 2026-12-08

### Added

- `tsuga_span_route`
- `tsuga_rum_route`
  - enabling and re-ranking RUM routes (`/enable`, `/modify-ranking`) is not modelled

## [4.0.0] - 2026-12-07

### Changed

- `tsuga_tag_policy`: `configuration.telemetry.drop_sample` is now an integer (0 through 100), following the API. Fractional values such as `25.5` are rejected at plan time.
- `tsuga_monitor`: `configuration.promql.conditions[].formula` is now read-only, following the API (conditions always compare the query's result). Remove it from your configuration.

### Breaking changes

- `tsuga_monitor`: the schema is now generated from the OpenAPI spec, which is the source of truth, so it follows the API where the hand-written schema differed. Update your configuration as follows:
  - The deprecated `condition` attribute of `metric`, `log` and `trace` configurations is removed; use `conditions`.
  - `group_by_fields[].limit` is a floating-point number (it was an integer); integer values in configuration still work.
  - `aggregation_alert_logic` is optional (the API picks a default when it is omitted), and `log_error_pattern.filter.team_ids` is optional.
  - Limits follow the spec, and are checked at plan time: `conditions` has 1 to 5 items, `queries` at least 1, `group_by_fields[].fields` at most 4 items of at most 250 characters (it no longer requires at least one), `message` at most 50000 characters, `owner` at least 1 character, `replace_null_with` at most 250, and the `env` and `services` of `log_error_pattern` 1 to 250 characters.
  - `tags` is an empty list, not null, when the API returns none.
  - Exactly one configuration type, one aggregate type per query and one function type per function must be set; this is now a plan-time schema check.
- `tsuga_slo`: the schema is now generated from the OpenAPI spec, which is the source of truth. Attribute names and nesting are unchanged, but:
  - `alerts[].configuration.burn_rate` and `alerts[].configuration.threshold` are plain numbers, as before (`burn_rate = 14.4`, `threshold = 99`), not objects.
  - `group_by_fields[].limit` is a floating-point number (it was an integer); integer values in configuration still work.
  - Limits follow the spec, and are checked at plan time: `description` at most 50000 characters, `owner` at least 1 character, `slice_size_minutes` between 30 and 1440 (it was 3 to 1440), `group_by_fields[].fields` at most 1 item (an empty list is no longer rejected at plan time), and the filter, formula and field lengths of queries.
  - `tags = []` is no longer rejected: an empty list is kept as is, and tags are an empty list, not null, when the API returns none.
  - Exactly one configuration type, one aggregate type per query, one function type per function, one normalizer type when `normalizer` is set, and one of `burn_rate` or `threshold` per alert must be set; this is now a plan-time schema check.
  - `target` and the alert `threshold` keep their exclusive 0 to 100 bounds, which the spec does not state.
- `tsuga_metric_route`: the schema is now generated from the OpenAPI spec, which is the source of truth. Update your configuration as follows:
  - **Breaking:** a processor is one object per type, as in the API, holding its own `id`, `description` and `tags`: `processors[].id` becomes `processors[].<type>.id` (`mapper`, `parse_attribute` or `creator`), and likewise for `description` and `tags`.
  - **Breaking:** the type-specific settings move under `params`: `mapper.map_attributes` becomes `mapper.params.map_attributes.attributes`, `parse_attribute.grok.*` becomes `parse_attribute.params.*` with `subtype = "grok"` (required), and `creator.format_string` and `creator.category` become `creator.params.format_string` and `creator.params.category`.
  - Limits follow the spec, and are checked at plan time, such as the lengths of text fields and the 1 to 50 `attributes` of a mapper.
  - Exactly one processor type, and one `params` type per processor, must be set; this is now a plan-time schema check. `tags` is an empty list, not null, when the API returns none.
- `tsuga_route`: the schema is now generated from the OpenAPI spec, which is the source of truth. Update your configuration as follows:
  - **Breaking:** a processor is one object per type, as in the API, holding its own `id`, `description` and `tags`: `processors[].id` becomes `processors[].<type>.id` (`mapper`, `parse_attribute`, `creator` or `split`), and likewise for `description` and `tags`.
  - **Breaking:** the type-specific settings move under `params`: `mapper.map_attributes`, `mapper.map_level` and `mapper.map_timestamp` become `mapper.params.map_attributes.attributes`, `mapper.params.map_level` and `mapper.params.map_timestamp`; `parse_attribute.{grok,url,user_agent,key_value}` become `parse_attribute.params.*`; `creator.{format_string,math_formula,category}` become `creator.params.*`; `split.items` becomes `split.params.items`.
  - **Breaking:** `math_formula.replace_missing_by_0` is renamed `replace_missing_by0`, as in the API, and `key_value.accept_standalone_key` is now required.
  - Limits follow the spec, and are checked at plan time, such as `query` at most 10000 characters (it was 50000) and 2 to 11 `split` items.
  - **Breaking:** `split` processors now nest up to 4 levels deep (it was 8). A route nested deeper fails to read (`Unknown type "split"`): flatten it to 4 levels with the previous provider version before upgrading.
  - **Breaking:** an omitted `override_target`, `replace_missing_by_empty` or `replace_missing_by0` is no longer sent as `false`, so the API default (`true`) applies. Set them to `false` explicitly to keep the previous behaviour.
  - Exactly one processor type, and one `params` type per processor, must be set; this is now a plan-time schema check. `tags` is an empty list, not null, when the API returns none.
- `tsuga_dashboard`: the schema is now generated from the OpenAPI spec, which is the source of truth, so it follows the API where the hand-written schema differed. Update your configuration as follows:
  - **Breaking:** the read-only `type` of every visualization block (`graphs[].visualization.<type>.type`) is removed, since the block itself names the type. Stop referencing it.
  - **Breaking:** `slo.organize_by` is one object per type, as in the API: `organize_by = { type = "team" }` becomes `organize_by = { team = {} }` and `organize_by = { type = "key", key = "env" }` becomes `organize_by = { key = { key = "env" } }`. Exactly one of `key`, `slo` and `team` must be set.
  - `precision` is a string, which is a number of decimals or `max`, as in the API (it was a number, so `max` was not supported); a number in configuration, such as `precision = 2`, still works.
  - `group_by[].limit` is a floating-point number (it was an integer); integer values in configuration still work.
  - `note.note` is optional, as in the API (it was required), and `slo.filters.tags` is a plain optional attribute.
  - Limits follow the spec, and are checked at plan time, such as the lengths of text fields, the allowed values of enumerations and the bounds of numbers. The grid layout, the formula references, the units of normalizers, the parameters of query functions and the required values of y-axis bounds and scales are still checked at plan time.
  - Exactly one visualization type, one aggregate type per query, one `events_overlay` type and one `slo.organize_by` type must be set; this is now a plan-time schema check.
  - `tags` and `cluster_ids` follow the API: `tags` is an empty list, not null, when the API returns none.
  - **Breaking:** `legend_mode` is removed from `query_value` and `query_value_connection` widgets, as the API does not support it there; remove it from your configuration.

### Added

- `tsuga_slo`: `rum` as a `data_source`; `normalizer` on time-based SLOs (`duration`, `data`, `percent`, `percent_fraction`, `date`, `level`, `cpu`, `none` or `custom`); `metric_kind` on queries; the query functions `log`, `power`, `sqrt` and `cumsum`; and the read-only `slo_id` of alerts and `fill` of queries (derived by the API). Variants the API adds later appear in the schema on the next spec refresh, with no provider code change.
- `tsuga_monitor`:
  - configuration types `log_error_pattern_increase`, `faulty_deployment` and `k8s_faulty_deployment`; `log_error_pattern.alert_on_first_occurrence`; `pause_until`; `metric_kind` on queries; the query functions `log`, `power`, `sqrt` and `cumsum`; and the read-only-by-default `condition.condition_type` of anomaly configurations (set by the API). Configuration types, aggregates and functions the API adds later (such as the RUM monitors) appear in the schema on the next spec refresh, with no provider code change.
  - `promql` configuration, for threshold monitors over a PromQL `query`, whose `conditions` read the query's result as `q1`. `timeframe` is read-only: Tsuga sets it from the query's longest range selector on save. Above 1, `consecutive_windows` × `timeframe` must not exceed 3 days, which the Tsuga API checks on apply.
- `tsuga_notification_integration`: read-only `*_last_chars` attributes (such as `token_last_chars`, `webhook_url_last_chars`) with the last characters of each secret, as the API returns them.
- `tsuga_notification_rule`: `cluster_ids_filter`, the cluster IDs that must match for the rule to fire. Omitting it, or leaving it empty, matches every cluster; removing it from a rule clears the filter.
- `tsuga_route`: the `geo_ip` parse processor, and the read-only `updated_at` of processors (also on `tsuga_metric_route`). Processor types and `params` types the API adds later appear in the schema on the next spec refresh, with no provider code change.
- `tsuga_dashboard`: the `timeline`, `group`, `gauge_promql`, `distribution_promql` and `heatmap_promql` visualizations; `events_overlay` (`logs`, `ongoing_alerts` or `service_deployments`) on timeseries, bar, heatmap and their connection and PromQL variants; `cluster_ids` on the dashboard; `group_id` and `tab_id` on graphs; `list_columns_aliases` on `list` visualizations; `normalizer` on `pie_connection` and `top_list_connection`; `slo.filters.keys` and `slo.organize_by.slo`. Visualizations and attributes the API adds later appear in the schema on the next spec refresh, with no provider code change.

### Removed

- **Breaking:** `hide_time` and `hide_transition` were removed from `slack` targets of `tsuga_notification_rule` and `tsuga_adaptive_notification_rule`, because the Tsuga API no longer supports them. Remove them from your configuration.
- **Breaking:** the read-only `type` of `tsuga_tag_policy` `configuration.telemetry` and `configuration.tsuga_asset` was removed, since the block itself names the type. Stop referencing it.

### Changed

- **Breaking:** `grafana_irm` in `tsuga_notification_integration` exposes `url` and `url_last_chars`, as in the Tsuga API, instead of `webhook_url` and `webhook_url_last_chars`. Rename them in your configuration.
- **Breaking:** `renotify` in `tsuga_notification_rule` targets and the `tsuga_adaptive_notification_rule` fallback target moved from `config` into each destination block (`config.slack.renotify` instead of `config.renotify`), as in the Tsuga API. Move it in your configuration.
- `tsuga_notification_rule`: schema is now generated from the OpenAPI spec. Apart from `renotify`, attribute names and nesting are unchanged, and the spec's limits (such as the allowed `priorities_filter`, `transition_types_filter` and `renotification_states` values, at most 50 tags, and tag value format) are checked at plan time instead of failing at apply. `tsuga_adaptive_notification_rule` shares the target schema, so its `fallback_target` and `tags` get the same checks and descriptions.
- `tsuga_adaptive_notification_rule`: schema is now generated from the OpenAPI spec, with its descriptions. Apart from `renotify`, attribute names and nesting are unchanged, and the spec's limits (such as at most 100 `monitor_ids`, at most 50 tags, tag value format and the allowed `renotification_states` values) are checked at plan time instead of failing at apply.
- `tsuga_notification_integration`: schema is now generated from the OpenAPI spec, with its descriptions. Attribute names and nesting are unchanged, and the spec's limits (HTTPS URLs without credentials for `webhook_url`, `url` and `site_url`, and the lengths of the text fields) are checked at plan time instead of failing at apply.
- `tsuga_custom_role`: schema is now generated from the OpenAPI spec, with its descriptions. Attribute names and nesting are unchanged. `name` is limited to 100 characters (it was 250), as the API requires, and the lengths of `team_ids`, `telemetry_query` and `values` items are checked at plan time.
- `name` of `tsuga_team`, `tsuga_ingestion_api_key`, `tsuga_operation_api_key` and `tsuga_rum_public_token` is checked as kebab-case at plan time, and so are the lengths of the list items of `team_override_fields` (`tsuga_ingestion_api_key`, `tsuga_rum_public_token`), `cluster_ids_filter` and email `addresses` (`tsuga_notification_rule`, `tsuga_adaptive_notification_rule`), as the API spec defines them, instead of failing at apply.
- **Breaking:** `tsuga_notification_silence`: the day windows of `schedule.recurring` moved under `schedule.recurring.weekly_schedule` (`schedule.recurring.weekly_schedule.monday` instead of `schedule.recurring.monday`), as in the Tsuga API. Move them in your configuration.
- `tsuga_notification_silence`: schema is now generated from the OpenAPI spec, with its descriptions. Apart from `weekly_schedule`, attribute names and nesting are unchanged, and the spec's limits (the allowed `priorities_filter` and `transition_types_filter` values, at least one window per weekday, and the lengths of text fields) are checked at plan time instead of failing at apply. `reason` is now required, as the API has always required it.
- `tsuga_tag_policy`: schema is now generated from the OpenAPI spec, with its descriptions. Apart from the removed `type`, attribute names and nesting are unchanged. `configuration.tsuga_asset.asset_types` now accepts `span-route`, `asset_types` may be empty (the API reads it as every type), and the spec's limits (such as at most 1000 `allowed_tag_values`, the lengths of text fields and `drop_sample` between 0 and 100) are checked at plan time instead of failing at apply. `tag_key` may be up to 250 characters (it was 128).

## [3.2.0] - 2026-11-18

### Added

- `tsuga_monitor`: `rum` and `anomaly_rum` configurations, for threshold and anomaly monitors over RUM data. They take the same attributes as `trace` and `anomaly_trace`.

## [3.1.2] - 2026-11-12

### Changed

- `tsuga_cloud_account`: schema is now generated from the OpenAPI spec. Connection fields are checked against the API's formats and lengths at plan time instead of failing at apply.

### Fixed

- `tsuga_cloud_account`: the GCP example used a `workload_identity_provider` the API rejects; it now uses the full resource name (`//iam.googleapis.com/projects/...`).
- `tsuga_user` data source: the API now returns `role` as an object; the data source reads its `type`, and still accepts the old string form.

## [3.1.1] - 2026-11-05

### Changed

- `tsuga_dashboard`, `tsuga_monitor`: faster plan and diff on large configurations; nested attribute types are now computed once per schema instead of at every visited path.

## [3.1.0] - 2026-10-28

### Added

- `tsuga_monitor`: `consecutive_windows` on `log`, `metric` and `trace` configurations: the number of consecutive `timeframe` windows that must all meet the conditions before the monitor alerts, at most 10. Leaving it out, or setting it to 1, keeps single-window evaluation, and removing it from a monitor returns it to single-window evaluation.

## [3.0.0] - 2026-10-26

### Removed

- **Breaking:** the `rolling` query function was removed from the Tsuga API. `tsuga_dashboard` no longer accepts `type = "rolling"` or `window` in query `functions`; `tsuga_monitor` and `tsuga_slo` no longer accept the `rolling` function block.

## [2.16.0] - 2026-10-23

### Added

- `tsuga_custom_role`: new resource managing custom global roles.

## [2.15.0] - 2026-10-20

### Added

- `tsuga_dashboard`: new widget types `timeseries_promql`, `bar_promql`, `pie_promql`, `query_value_promql`, `top_list_promql`, `list_rum`, `slo`, `slo_over_time` and `slo_uptime`.
- `tsuga_dashboard`: queries accept `source = "rum"`, the `cumsum` function, `fill` and `metric_kind`.
- `tsuga_dashboard`: new widget settings `custom_link` and `group_by_mode` (bar, pie, top list, timeseries, table), `thresholds` (bar, timeseries), `line_style_options` (timeseries, timeseries connection), `legend_mode` (top list), `column_sizes` and `default_sorting` (table), `group` (heatmap, distribution) and `y_axis_settings` (heatmap).
- `tsuga_dashboard`: `time_preset` accepts `past-15-days`.

## [2.14.0] - 2026-10-20

### Fixed

- `tsuga_team` data source: looking a team up by `name` now uses the API `name` filter. It used to read only the first 100 teams, so teams past that returned "Team not found".

### Added

- Plan-time validation of TQL queries on:
  - `tsuga_route`
  - `tsuga_metric_route`
  - `tsuga_monitor`
  - `tsuga_slo`
  - `tsuga_dashboard`
  - `tsuga_notification_rule`
  - `tsuga_notification_silence`.
- `tsuga_dashboard`: widget attributes are now validated:
  - `layout`
  - graph `id` uniqueness
  - `formula` query references (`q1`..`qN`)
  - `rolling`/`time-offset` query functions
  - `y_axis_settings` (`number` bound requires `value`, `pow` scale requires `exponent`).
- `tsuga_dashboard`: validate `normalizer.unit` per-type unit list (`duration`, `data`) or length bound (`custom`).

### Changed

- **Breaking:** `tsuga_dashboard` widgets that violate the validations above now fail at plan time instead of being accepted.

### Added

- Requests now include the `x-tsuga-source-terraform-version` header, set to the Terraform version reported by the CLI, when it is known.

## [2.13.0] - 2026-10-19

### Added

- `tsuga_rum_public_token`: new resource for RUM public tokens.
- `tsuga_operation_api_key`: new resource for operation API keys.

### Changed

- `tsuga_ingestion_api_key`: omitting `team_override_fields` now clears them. Previously the stored value was kept, so they could never be unset from Terraform.

## [2.12.0] - 2026-10-15

### Added

- `tsuga_adaptive_notification_rule`: new resource for adaptive notification rules. Dropping `monitor_ids` or `slo_ids` clears that list.

## [2.11.0] - 2026-10-15

### Added

- `tsuga_monitor_folder`: new resource organizing monitors into folders.
- `tsuga_monitor`: `folder_id`, the monitor folder holding the monitor. Dropping it moves the monitor out of its folder.

## [2.10.0] - 2026-09-30

### Added

- `tsuga_metric_route`: new resource for metric routes.

## [2.9.0] - 2026-09-24

### Added

- `tsuga_notification_integration`: `owner`, the team that owns the integration.

## [2.8.0] - 2026-09-17

### Added

- `tsuga_dashboard`: `time_bucket` on the `timeseries` widget.
- `tsuga_dashboard`: `legend_mode` on the `bar`, `pie`, `query_value` and `timeseries` widgets.
- `tsuga_dashboard`: `is_stacked` on the `top_list` widget, requesting stacked rendering.

## [2.7.0] - 2026-09-16

### Added

- `tsuga_dashboard`: `filters[].exclude` inverts a dashboard-wide filter so widgets exclude matching telemetry.

## [2.6.0] - 2026-09-10

### Added

- `tsuga_notification_integration`: new resource managing notification destinations.

## [2.5.1] - 2026-09-09

### Fixed

- Pulled high-severity transport security issue from https://github.com/grpc/grpc-go/pull/9365

## [2.5.0] - 2026-09-08

### Added

- Added WASM exports to the Terraform provider.

## [2.4.0] - 2026-09-01

### Added

- `tsuga_cloud_account`: new `azure` connection block, taking `client_id`, `subscription_id` and `tenant_id`. Mutually exclusive with `aws` and `gcp`, immutable, and `cloud_account_id` is derived from `subscription_id`.

### Fixed

- Updated `go.mod` dependencies to latest available.

## [2.3.0] - 2026-08-26

### Added

- `tsuga_notification_rule`: new `targets.config.servicenow`, `targets.config.google_chat` and `targets.config.jira` destination blocks. `jira` takes `project_key` and `issue_type`, plus the optional `open_status` and `closed_status`.

### Changed

- `tsuga_notification_rule`: the target-level `renotify_config` block is now `targets.config.renotify`, alongside the destination block, matching where the API reads it. This breaks existing configuration, and repeat notifications never took effect from the old location. It cannot be combined with a `jira` destination, which files one issue per notification.

### Removed

- `tsuga_slo`: removed `fill` from aggregation queries. The API derives it from the SLO type (`zero` for event SLOs, `null` for time SLOs).

## [2.2.4] - 2026-08-13

### Added

- `tsuga_dashboard_folder`: new resource managing dashboard folders. Supports `name`, `owner`, `parent_folder_id` (folders nest one level deep) and `tags`.
- `tsuga_dashboard`: new `folder_id` attribute placing the dashboard in a dashboard folder. Omit it to keep the dashboard outside any folder.

## [2.2.3] - 2026-08-12

### Added

- `tsuga_monitor`: new `configuration.anomaly_trace` block for anomaly monitors over trace aggregations.
- `tsuga_monitor` and `tsuga_slo`: `time_aggregate` (`avg`, `sum`, `min`, `max`, `last`) on aggregation queries, the per-series rollup applied within each time bucket before the cross-series aggregate. When omitted, the API derives a default from the metric type.
- `tsuga_dashboard`: `time_aggregate` on widget queries.
- `tsuga_dashboard`: new `visualization.list_spans` widget listing individual spans, with `query`, `list_columns`, `list_columns_size` and `default_sorting`.
- `tsuga_dashboard`: `default_sorting` on the `list` and `list_connection` widgets. It requires at least one entry — omit the attribute rather than setting it to an empty list.
- `tsuga_dashboard`: `is_cell_wrapped` on the `list`, `list_spans` and `list_connection` widgets, controlling whether cell contents wrap instead of being truncated.
- `tsuga_tag_policy`: `metric-route` asset type.

### Changed

- `tsuga_monitor`: `timeframe` is now validated at plan time (at least 1 minute, and between 5 and 1440 minutes for anomaly monitors), and `dashboard_id` must be between 1 and 250 characters, matching the API.
- `tsuga_notification_silence`: schedule times are now validated at plan time instead of failing on apply.

### Fixed

- `tsuga_dashboard`: the `normalizer.type` validator now accepts `none` and `percent-fraction`.

## [2.2.2] - 2026-07-21

### Fixed

- Fixed an issue related to log route samples.

## [2.2.1] - 2026-07-13

### Added

- Support the `query_string` attribute on notification rules to narrow which alert transitions trigger the rule, matching on the monitor transition group key and the monitor's tags.

## [2.2.0] - 2026-07-07

### Added

- Added the `tsuga_cloud_account` resource to connect AWS and GCP cloud accounts for inventory scanning.

### Fixed

- `tsuga_team` no longer shows `id -> (known after apply)` on an in-place update (e.g. editing the description). The team `id` is now held stable in the plan, so resources referencing it (team memberships, tag policies) no longer show spurious diffs.

## [2.1.6] - 2026-07-02

### Removed

- Removed support for SLOs with a 28-day timeframe.

## [2.1.5] - 2026-07-01

### Added

- Support SLOs.
- Support the `sort_order` (`asc` / `desc`) and `replace_null_with` attributes on `group_by_fields` for monitor and dashboard group-by.

## [2.1.4] - 2026-06-23

### Added

- Support the `field` attribute on the `count` aggregate for monitor and dashboard queries. The `count` block previously had no `field`, so it was silently dropped before being sent to the API. Counting a field on the metrics data source (where the query engine requires a field) is now reachable. `count` without a field stays valid on the logs and traces data sources.

## [2.1.3] - 2026-06-18

### Added

- Support the `log`, `power`, `sqrt`, and `increase` query functions on dashboards.
- Add dashboard visualization types: `gauge`, `distribution`, `heatmap`, `list-log-patterns`, and the connection-based `bar`, `pie`, `top-list`, and `query-value` variants.
- Add the `cpu` data normalizer, `timeseries` smoothing, and graph description alignment fields to dashboards.
- Add the `category` creator subtype for routes.
- Add the `rum-public-token` asset type for tag policies.

## [2.1.2] - 2026-06-17

### Fixed

- Fix the `tsuga_monitor` example.
- Always pass teamOverrideFields for ingestion API keys.

## [2.1.1] - 2026-05-18

### Changed

- Regenerate the provider against the latest API spec.

## [2.0.3] - 2026-05-11

### Changed

- Migrate retention policies' `durationDays` to an integer type.

## [2.0.2] - 2026-04-29

### Changed

- Regenerate the provider from the updated Go SDK / API spec.

## [2.0.1] - 2026-04-22

### Added

- Allow the `percent` normalizer on dashboard queries.

## [2.0.0] - 2026-04-21

### Added

- Add alias examples and time offsets to dashboards.

### Fixed

- Fix provider examples.

## [1.2.3] - 2026-04-07

### Added

- Expose custom usage tags.

### Fixed

- Fix provider examples and configuration.

## [1.2.2] - 2026-03-24

### Changed

- Use a pointer so the monitor `condition` field is non-computed.

## [1.2.1] - 2026-03-24

### Deprecated

- Deprecate the monitor `condition` field.

## [1.2.0] - 2026-03-23

### Added

- Support trace monitors and multiple monitor conditions.

---

Releases up to and including v1.1.1 predate this changelog; see the
[GitHub Releases](https://github.com/tsuga-dev/terraform-provider-tsuga/releases)
page for their artifacts.
