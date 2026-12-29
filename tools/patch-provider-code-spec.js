#!/usr/bin/env node

/**
 * Patches provider-code-spec.json before Go code generation.
 *
 * Currently applies:
 *  - team datasource: sets `id` and `name` to computed_optional so users can
 *    look up a team by either field.
 *  - custom_usage_tag resource: adds requires_replace plan modifier to tag_key
 *    so that changing the key forces destroy + recreate (the API has no update).
 *  - team resource: adds use_state_for_unknown to `id` so an in-place update
 *    (e.g. editing the description) keeps the id known in the plan instead of
 *    showing `id -> (known after apply)`, which otherwise cascades spurious
 *    diffs onto resources that reference it (team memberships, tag policies).
 *  - team_membership resource: adds requires_replace to user_id and team_id (the
 *    API only updates the role) and sets the resource description.
 *  - dashboard_folder and monitor_folder resources: make parent_folder_id
 *    plain optional. The API returns it only for nested folders, so codegen
 *    marks it computed_optional, and terraform then carries the prior parent
 *    into the plan when the attribute is dropped, making a move back to top
 *    level unplannable.
 *    Also adds use_state_for_unknown to `id` (same reason as the team resource,
 *    and folders reference each other through parent_folder_id) and to `tags`,
 *    so a config that omits tags keeps the stored ones instead of planning
 *    `(known after apply)` on every update.
 *  - ingestion_api_key and rum_public_token resources: make
 *    team_override_fields plain optional. The OpenAPI spec lists it in
 *    `required`, but `anyOf` allows null. Omitting it in terraform sends null,
 *    which clears the fields; computed_optional would instead keep the stored
 *    value, so the fields could never be unset.
 *  - rum_public_token resource: adds requires_replace to application_type,
 *    which the API fixes at creation, and use_state_for_unknown to token,
 *    which never changes after creation.
 *  - operation_api_key resource: turns permissions into a map keyed by the
 *    API's resource types. Codegen would strip the hyphens from those keys
 *    (`dashboard-folder` becomes `dashboardfolder`), and a map also accepts
 *    resource types added to the API later.
 *    Also adds use_state_for_unknown to `id` and `key_last_characters`, which
 *    never change after creation, and to `tags`, so a config that omits tags
 *    keeps the stored ones instead of planning `(known after apply)` on every
 *    update.
 *  - operation_api_key and rum_public_token resources: declare tags with the
 *    shared resource_team tag type, as the hand-written resources do. Codegen
 *    would give each its own type, which the expandTags/flattenTags helpers
 *    cannot read.
 *  - ingestion_api_key and operation_api_key resources: mark key sensitive and
 *    add use_state_for_unknown to it. The API returns the key only on creation
 *    and never rotates it, so plans keep the stored value instead of showing
 *    `key -> (known after apply)`.
 *  - notification_rule and adaptive_notification_rule resources (their target configs are
 *    expanded from a discriminated oneOf by expand-oneof.js): the oneOf blocks and the free-text
 *    fields the response echoes (query_string, teams, jira statuses, monitor_ids, slo_ids) are
 *    plain optional, since computed_optional would plan unselected blocks as `(known after apply)`
 *    and keep a value dropped from the config. ExactlyOneOf across the destinations, which the
 *    spec cannot express. tags use the shared resource_team tag type, as for the other
 *    resources. notification_rule: cluster_ids_filter defaults to an empty list, so omitting it
 *    clears the filter.
 *  - notification_silence resource (its schedule and teamsFilter are expanded by expand-oneof.js):
 *    the schedule blocks, the weekdays, time_zone, teams, query_string and notification_rule_ids are
 *    plain optional (computed_optional would plan unselected blocks as `(known after apply)` and
 *    keep a value dropped from the config); ExactlyOneOf across the schedule blocks, which the
 *    spec cannot express; tags use the shared resource_team tag type.
 *  - tag_policy resource (its configuration is expanded from a discriminated oneOf by
 *    expand-oneof.js): the configuration blocks, team_scope, description and drop_sample are plain
 *    optional (computed_optional would plan unselected blocks as `(known after apply)` and keep a
 *    value dropped from the config); ExactlyOneOf across telemetry and tsuga_asset, which the
 *    spec cannot express; use_state_for_unknown on `id`.
 *  - custom_role resource (its teamScope is expanded from a discriminated oneOf by expand-oneof.js):
 *    `assets` becomes a map keyed by the spec's resource types, with a key OneOf, a value OneOf
 *    and a validator for the read-only types, all derived from the spec; team_ids and telemetry
 *    are sets, as their order is irrelevant; description and telemetry_query are plain optional
 *    so dropping them clears them (team_ids too, as the response omits it for the all and public
 *    scopes); id uses use_state_for_unknown.
 *  - monitor and slo resources (their configuration, and the unions inside it, are expanded
 *    from discriminated oneOfs by expand-oneof.js): blocks and echoed fields are plain optional except
 *    the values the API fills in, ExactlyOneOf across the blocks of each union, numbers are float64,
 *    id uses use_state_for_unknown, tags use the shared resource_team tag type.
 *  - dashboard resource (every discriminated union below its body is expanded by expand-oneof.js,
 *    the normalizers, y-axis bounds and scales and query functions into one object with a
 *    `type` enum): as monitor and slo, with tags and time_preset left computed, an AtLeastOneOf on
 *    the filters of SLO widgets, and the spec's string patterns, item bounds and half-open
 *    number bounds as validators.
 *  - metric_route and route resources (their processors, and the params inside them, are expanded
 *    from discriminated oneOfs by expand-oneof.js, with split branches cut at a fixed depth): as
 *    monitor and slo, with the values the API fills in (tags, defaulted flags, grok samples) left
 *    computed, and the processors' updated_at read-only.
 *  - cloud_account resource (its request body is expanded from a discriminated
 *    oneOf by expand-oneof.js): the spec cannot express that exactly one of
 *    aws, gcp and azure is set, so adds ExactlyOneOf across them. Also makes
 *    the three blocks plain optional (codegen marks them computed_optional,
 *    which would plan the unselected ones as `(known after apply)`) with
 *    requires_replace on their fields (connection settings are immutable); makes
 *    account_friendly_name plain optional (computed_optional would keep the
 *    stored name when it is dropped from the config, so it could never be
 *    cleared); and adds use_state_for_unknown to `id`, as for the team resource.
 *  - sensitive_data_scanner_rule resource (the config of logs and of spans is expanded from a
 *    discriminated oneOf by expand-oneof.js): `key` is required with requires_replace (codegen reads
 *    it from the response, as there is no create endpoint); the config blocks are plain optional
 *    with ExactlyOneOf; mask_length is an int64; the read-only rule details use use_state_for_unknown.
 *  - synthetic_variable and synthetic_secret resources: `owner` requires replace; the value of a
 *    secret is sensitive, with a secrets_version to send it again.
 *  - synthetic_test resource: the value of a secret variable is sensitive, with a secrets_version
 *    to send it again; its union blocks are plain optional with ExactlyOneOf and its `tags` default
 *    to none.
 *  - synthetic resources and data sources: monitor_status, created_at and updated_at are left out.
 *  - every resource: validators tfplugingen does not generate, derived from the spec: list and
 *    set item constraints (enum, length, excluded literal), bounded numbers (as float64 with
 *    Between) and the `kebab-case` string format.
 */
const fs = require("fs");

function fail(message) {
  console.error(message);
  process.exit(1);
}

if (process.argv.length < 4) {
  fail("Usage: patch-provider-code-spec.js <provider-code-spec.json> <expanded-openapi.json>");
}

const specPath = process.argv[2];
const spec = JSON.parse(fs.readFileSync(specPath, "utf8"));

/**
 * Recursively find an attribute by name in the schema (checks top-level and
 * nested attributes inside single_nested objects).
 */
function findAttr(attributes, name) {
  for (const attr of attributes) {
    if (attr.name === name) return attr;
    const nested = attr.single_nested?.attributes;
    if (nested) {
      const found = findAttr(nested, name);
      if (found) return found;
    }
  }
  return null;
}

function requireEntry(entries, kind, name) {
  const entry = entries.find((e) => e.name === name);
  if (!entry) fail(`${name} ${kind} not found in spec`);
  return entry;
}

const requireDatasource = (name) => requireEntry(spec.datasources, "datasource", name);
const requireResource = (name) => requireEntry(spec.resources, "resource", name);

function requireAttr(entry, name) {
  const attr = findAttr(entry.schema.attributes, name);
  if (!attr) fail(`${name} attribute not found in ${entry.name}`);
  return attr;
}

const STRING_PLAN_MODIFIER = "github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier";
const LIST_PLAN_MODIFIER = "github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier";

// A single custom plan modifier, in the shape tfplugingen-framework expects.
const planModifier = (importPath, definition) => [
  {
    custom: {
      imports: [{path: importPath}],
      schema_definition: definition,
    },
  },
];

const team = requireDatasource("team");
for (const name of ["id", "name"]) {
  requireAttr(team, name).string.computed_optional_required = "computed_optional";
}

// custom_usage_tag: tag_key requires replace (no update endpoint exists)
requireAttr(requireResource("custom_usage_tag"), "tag_key").string.plan_modifiers = planModifier(
  STRING_PLAN_MODIFIER,
  "stringplanmodifier.RequiresReplace()",
);

// team: id is stable for the team lifetime; keep it known across in-place
// updates so dependent resources don't see spurious diffs.
requireAttr(requireResource("team"), "id").string.plan_modifiers = planModifier(
  STRING_PLAN_MODIFIER,
  "stringplanmodifier.UseStateForUnknown()",
);

// team_membership: the user and team of a membership cannot change (the API only updates the role).
const teamMembership = requireResource("team_membership");
teamMembership.schema.description = "A membership of a user in a team";
for (const name of ["user_id", "team_id"]) {
  requireAttr(teamMembership, name).string.plan_modifiers = planModifier(
    STRING_PLAN_MODIFIER,
    "stringplanmodifier.RequiresReplace()",
  );
}

for (const folderResourceName of ["dashboard_folder", "monitor_folder"]) {
  const folder = requireResource(folderResourceName);
  requireAttr(folder, "parent_folder_id").string.computed_optional_required = "optional";
  requireAttr(folder, "id").string.plan_modifiers = planModifier(
    STRING_PLAN_MODIFIER,
    "stringplanmodifier.UseStateForUnknown()",
  );
  requireAttr(folder, "tags").list_nested.plan_modifiers = planModifier(
    LIST_PLAN_MODIFIER,
    "listplanmodifier.UseStateForUnknown()",
  );
}

for (const keyResourceName of ["ingestion_api_key", "rum_public_token"]) {
  requireAttr(requireResource(keyResourceName), "team_override_fields").list.computed_optional_required = "optional";
}

const rumPublicToken = requireResource("rum_public_token");
requireAttr(rumPublicToken, "application_type").string.plan_modifiers = planModifier(
  STRING_PLAN_MODIFIER,
  "stringplanmodifier.RequiresReplace()",
);
requireAttr(rumPublicToken, "token").string.plan_modifiers = planModifier(
  STRING_PLAN_MODIFIER,
  "stringplanmodifier.UseStateForUnknown()",
);

const operationApiKey = requireResource("operation_api_key");
const permissions = requireAttr(operationApiKey, "permissions");
delete permissions.single_nested;
permissions.map = {
  computed_optional_required: "required",
  element_type: {string: {}},
  description:
  "Resource types the key can act on, each mapped to `read` or `write`. `write` also grants read access. " +
    "A resource type absent from the map is not accessible to the key at all. " +
    "Keys are API resource types such as `dashboard`, `dashboard-folder` or `logs`.",
  validators: [
    {
      custom: {
        imports: [
          {path: "github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"},
          {path: "github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"},
        ],
        schema_definition: 'mapvalidator.ValueStringsAre(stringvalidator.OneOf("read", "write"))',
      },
    },
  ],
};
requireAttr(operationApiKey, "tags").list_nested.plan_modifiers = planModifier(
  LIST_PLAN_MODIFIER,
  "listplanmodifier.UseStateForUnknown()",
);
for (const name of ["id", "key_last_characters"]) {
  requireAttr(operationApiKey, name).string.plan_modifiers = planModifier(
    STRING_PLAN_MODIFIER,
    "stringplanmodifier.UseStateForUnknown()",
  );
}

for (const tagsResourceName of ["operation_api_key", "rum_public_token", "notification_rule", "adaptive_notification_rule", "notification_integration", "notification_silence", "monitor", "slo", "metric_route", "route", "span_route", "rum_route", "dashboard", "synthetic_test"]) {
  requireAttr(requireResource(tagsResourceName), "tags").list_nested.nested_object.custom_type = {
    import: {path: "terraform-provider-tsuga/internal/resource_team"},
    type: "resource_team.TagsType{ObjectType: types.ObjectType{AttrTypes: resource_team.TagsValue{}.AttributeTypes(ctx)}}",
    value_type: "resource_team.TagsValue",
  };
}

for (const keyResourceName of ["ingestion_api_key", "operation_api_key"]) {
  const key = requireAttr(requireResource(keyResourceName), "key").string;
  key.sensitive = true;
  key.description = "The full API key value. Only available at creation time; not retrievable afterwards.";
  key.plan_modifiers = planModifier(STRING_PLAN_MODIFIER, "stringplanmodifier.UseStateForUnknown()");
}

const cloudAccount = requireResource("cloud_account");
requireAttr(cloudAccount, "id").string.plan_modifiers = planModifier(
  STRING_PLAN_MODIFIER,
  "stringplanmodifier.UseStateForUnknown()",
);
requireAttr(cloudAccount, "account_friendly_name").string.computed_optional_required = "optional";
for (const name of ["aws", "gcp", "azure"]) {
  const block = requireAttr(cloudAccount, name).single_nested;
  block.computed_optional_required = "optional";
  // Object-level plan modifiers run on null blocks and the generated
  // ValueFromObject rejects null objects, so replace on each field instead.
  for (const attr of block.attributes) {
    attr.string.plan_modifiers = planModifier(STRING_PLAN_MODIFIER, "stringplanmodifier.RequiresReplace()");
  }
}
requireAttr(cloudAccount, "aws").single_nested.validators = [
  {
    custom: {
      imports: [
        {path: "github.com/hashicorp/terraform-plugin-framework-validators/objectvalidator"},
        {path: "github.com/hashicorp/terraform-plugin-framework/path"},
      ],
      schema_definition:
      'objectvalidator.ExactlyOneOf(path.MatchRoot("aws"), path.MatchRoot("gcp"), path.MatchRoot("azure"))',
    },
  },
];

const kindOf = (attr) => Object.keys(attr).find((key) => key !== "name");

// Calls fn(attr, kind, name) on every attribute, nested ones included.
function walkAttrs(attributes, fn) {
  for (const attr of attributes) {
    const kind = kindOf(attr);
    const body = attr[kind];
    fn(body, kind, attr.name, attr);
    const nested = body.attributes || body.nested_object?.attributes;
    if (nested) walkAttrs(nested, fn);
  }
}

// Exactly one attribute of an object is set, which the spec cannot express (a oneOf is lost when
// expanded). internal/validators.ExactlyOneOf, placed on the object holding the blocks.
const SHARED_VALIDATORS = "terraform-provider-tsuga/internal/validators";
const exactlyOneOf = (summary, noun) => [
  {
    custom: {
      imports: [{path: SHARED_VALIDATORS}],
      schema_definition: `validators.ExactlyOneOf(${JSON.stringify(summary)}, ${JSON.stringify(noun)})`,
    },
  },
];

// Blocks expanded from a oneOf, and the given optional free text the response echoes, are plain
// optional: codegen marks them computed_optional, which would plan the unselected blocks as
// `(known after apply)` on every update and keep a value that was dropped from the config.
function makeOptional(resource, names) {
  walkAttrs(resource.schema.attributes, (attr, kind, name) => {
    if ((kind === "single_nested" || names.includes(name)) && attr.computed_optional_required === "computed_optional") {
      attr.computed_optional_required = "optional";
    }
  });
}
// The spec cannot express that exactly one destination is set: validators.ExactlyOneOf.
function patchNotificationRule(resource, targetAttributes, optionalNames) {
  makeOptional(resource, optionalNames);
  requireEntry(targetAttributes, "attribute", "config").single_nested.validators = exactlyOneOf("Invalid target config", "destination");
}

const notificationRule = requireResource("notification_rule");
patchNotificationRule(
  notificationRule,
  requireAttr(notificationRule, "targets").list_nested.nested_object.attributes,
  ["query_string", "teams", "open_status", "closed_status"],
);
// Omitting cluster_ids_filter clears it: the API treats an omitted or empty filter alike, so the
// attribute defaults to an empty list.
requireAttr(notificationRule, "cluster_ids_filter").list.default = {
  custom: {
    imports: [
      {path: "github.com/hashicorp/terraform-plugin-framework/resource/schema/listdefault"},
      {path: "github.com/hashicorp/terraform-plugin-framework/attr"},
      {path: "github.com/hashicorp/terraform-plugin-framework/types"},
    ],
    schema_definition: "listdefault.StaticValue(types.ListValueMust(types.StringType, []attr.Value{}))",
  },
};

const integration = requireResource("notification_integration");
// The API never returns a secret, only its `<name>_last_chars`: the secret request fields are
// sensitive. They are also write-only, which the code spec cannot express; the resource's Schema
// method marks every sensitive string write-only.
const INTEGRATION_SECRETS = [
  "setting.google_chat.webhook_url",
  "setting.grafana_irm.url",
  "setting.incident_io.token",
  "setting.jira.api_token",
  "setting.jira_service_management.api_key",
  "setting.microsoft_teams.webhook_url",
  "setting.pagerduty.integration_key",
  "setting.rootly.token",
  "setting.servicenow.password",
  "setting.squadcast.webhook_url",
  "setting.webhook.authentication.basic.password",
  "setting.webhook.authentication.bearer.token",
  "setting.webhook.authentication.custom_header.value",
  "setting.webhook.url",
];
for (const secretPath of INTEGRATION_SECRETS) {
  let attributes = integration.schema.attributes;
  let attr;
  for (const name of secretPath.split(".")) {
    if (!attributes) fail(`${secretPath} not found in ${integration.name}`);
    attr = requireEntry(attributes, "attribute", name);
    attributes = attr.single_nested?.attributes;
  }
  if (!attr.string) fail(`${secretPath} is not a string attribute in ${integration.name}`);
  attr.string.sensitive = true;
}
walkAttrs(integration.schema.attributes, (attr, kind, name) => {
  // custom_headers is required by the spec, but the provider sends {} when it is omitted.
  if ((kind === "single_nested" && attr.computed_optional_required === "computed_optional") || name === "custom_headers") {
    attr.computed_optional_required = "optional";
  }
});
const integrationSetting = requireAttr(integration, "setting").single_nested;
const authentication = requireAttr(integration, "authentication").single_nested;
integrationSetting.validators = exactlyOneOf("Invalid integration setting", "integration");
authentication.validators = exactlyOneOf("Invalid webhook authentication", "authentication method");
// Changing which integration is set replaces the resource (the API cannot change the type);
// settingTypeRequiresReplaceModifier lives in the resource package.
integrationSetting.plan_modifiers = planModifier("github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier", "settingTypeRequiresReplaceModifier{}");
// secrets_version is provider-only: write-only secrets are never in state, so Terraform cannot see a rotation.
integration.schema.attributes.push({
  name: "secrets_version",
  string: {
    computed_optional_required: "optional",
    description:
    "Secrets are write-only and never stored in state, so Terraform cannot detect when one changes. Set this to any new value after rotating a secret to have it sent again.",
  },
});

const notificationSilence = requireResource("notification_silence");
makeOptional(notificationSilence, [
  "teams", "time_zone", "query_string", "notification_rule_ids",
  "monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday",
]);

requireAttr(notificationSilence, "schedule").single_nested.validators = exactlyOneOf("Invalid schedule", "schedule");
// The spec's descriptions name sibling fields in camelCase; Terraform users see snake_case.
walkAttrs(notificationSilence.schema.attributes, (attr) => {
  attr.description &&= attr.description.replace(/`([a-z]+(?:[A-Z][a-z]*)+)`/g, (_, name) =>
    `\`${name.replace(/[A-Z]/g, (c) => `_${c.toLowerCase()}`)}\``);
});

const tagPolicy = requireResource("tag_policy");
makeOptional(tagPolicy, ["description", "drop_sample"]);
requireAttr(tagPolicy, "configuration").single_nested.validators = exactlyOneOf("Invalid configuration", "configuration type");
requireAttr(tagPolicy, "id").string.plan_modifiers = planModifier(STRING_PLAN_MODIFIER, "stringplanmodifier.UseStateForUnknown()");

const replaceOrThrow = (text, from, to) => {
  if (!(typeof from === "string" ? text.includes(from) : from.test(text))) throw new Error(`patch target not found: ${from}`);
  return text.replace(from, to);
};

// Keep in sync with apiUnions in internal/provider/api_value.go.
const UNION_ATTRIBUTES = ["visualization", "events_overlay", "organize_by", "configuration", "aggregate", "functions", "normalizer", "processors", "params", "jit_config", "config", "links", "connection_params", "auth", "setting", "schedule", "steps", "variables"];
const isUnion = (attributes) => attributes.every((attr) => attr.single_nested);
function patchUnionResource(resource, description, apiFilled) {
  walkAttrs(resource.schema.attributes, (attr, kind, name) => {
    if (attr.computed_optional_required === "computed_optional" && !apiFilled.includes(name)) {
      attr.computed_optional_required = "optional";
    }
  });
  walkAttrs(resource.schema.attributes, (attr, kind, name) => {
    if (!UNION_ATTRIBUTES.includes(name)) return;
    if (kind === "single_nested" && isUnion(attr.attributes)) attr.validators = exactlyOneOf(`Invalid ${name}`, `${name} type`);
    else if (kind === "list_nested" && isUnion(attr.nested_object.attributes)) attr.nested_object.validators = exactlyOneOf(`Invalid ${name}`, `${name} type`);
  });
  requireAttr(resource, "id").string.plan_modifiers = planModifier(STRING_PLAN_MODIFIER, "stringplanmodifier.UseStateForUnknown()");
  resource.schema.description = description;
}
const monitor = requireResource("monitor");
// `pause_until` stays computed so applies don't undo snoozes set from the UI (a snooze cannot be removed from Terraform).
patchUnionResource(monitor, "Monitor allowing to send alerts based on telemetry data", [
  "tags", "cluster_ids", "pause_until", "aggregation_alert_logic", "condition_type",
]);
// The spec types numbers as float64-compatible; use Float64 so integral and fractional values round-trip.
walkAttrs(monitor.schema.attributes, (attr, kind, name, holder) => {
  if (kind === "number") {
    holder.float64 = holder.number;
    delete holder.number;
  }
});
requireAttr(monitor, "configuration").single_nested.description =
  "Monitor evaluation configuration. Set exactly one block (e.g. `log`, `metric`, `anomaly_log`); it determines the telemetry source, condition shape and evaluation rules.";
// The spec describes the monitor's `dashboard_id` and `links` for API requests (`dashboardId`,
// `null`), including combinations the provider rejects, so both are reworded for Terraform users.
requireAttr(monitor, "dashboard_id").string.description =
  "ID of the dashboard linked to this monitor for context when investigating alerts. When `links` is set, the monitor's dashboard is its first `dashboard` link: set `dashboard_id` to that link's `dashboard_id`, or leave it out. Without `links`, removing `dashboard_id` unlinks the dashboard, and a monitor that never set it keeps the dashboard chosen in the Tsuga app.";
walkAttrs(monitor.schema.attributes, (attr, kind, name) => {
  if (kind === "list_nested" && name === "links") {
    attr.description =
      "Custom links listed on the alert page of this monitor, in this order, after the links Tsuga derives from the monitor. Leave `links` out to keep the monitor's current links, including those added in the Tsuga app; `links = []` removes them. When `dashboard_id` is also set, `links` must include a `dashboard` link to that dashboard before any other `dashboard` link; links of other types can come first.";
  }
});

// Optional attributes set to `[]` or `""` are read back as null on import and export (flattenAPIValue
// has no prior there), so reject them. `links = []` removes a monitor's links, while leaving `links`
// out keeps them.
const EMPTY_ALLOWED = ["field", "functions", "links"];
const NON_EMPTY = {
  list: ["listvalidator", "SizeAtLeast"],
  list_nested: ["listvalidator", "SizeAtLeast"],
  set: ["setvalidator", "SizeAtLeast"],
  string: ["stringvalidator", "LengthAtLeast"],
};
function rejectEmpty(resource, emptyAllowed) {
  walkAttrs(resource.schema.attributes, (attr, kind, name) => {
    const rule = NON_EMPTY[kind];
    if (rule && !emptyAllowed.includes(name) && attr.computed_optional_required === "optional") {
      const [pkg, fn] = rule;
      attr.validators = [
        ...(attr.validators || []),
        {
          custom: {
            imports: [{path: `github.com/hashicorp/terraform-plugin-framework-validators/${pkg}`}],
            schema_definition: `${pkg}.${fn}(1)`,
          },
        },
      ];
    }
  });
}
walkAttrs(monitor.schema.attributes, (attr, kind, name) => {
  if (kind === "list" && name === "fields") {
    attr.description = replaceOrThrow(attr.description, "Empty or omitted means", "An empty list (`[]`) means");
  }
});
rejectEmpty(monitor, EMPTY_ALLOWED);

const slo = requireResource("slo");
patchUnionResource(slo, "Service Level Objective: its SLI configuration, target percentage, rolling timeframe, cluster scope, and attached alerts", [
  "tags", "cluster_ids", "description", "metric_kind", "fill",
]);
// The API keeps the stored description when a PUT omits it.
requireAttr(slo, "description").string.plan_modifiers = planModifier(STRING_PLAN_MODIFIER, "stringplanmodifier.UseStateForUnknown()");
// The API requires these bounds to be exclusive, which the spec cannot express (validators.go).
function exclusiveBetween(attr, lower, upper) {
  attr.validators = [
    ...(attr.validators || []),
    {custom: {imports: [{path: "github.com/hashicorp/terraform-plugin-framework/schema/validator"}], schema_definition: `exclusiveBetween(${lower}, ${upper})`}},
  ];
}
exclusiveBetween(slo.schema.attributes.find((attr) => attr.name === "target").number, 0, 100);
const alertConfiguration = requireAttr(slo, "alerts").list_nested.nested_object.attributes.find((attr) => attr.name === "configuration").single_nested;
alertConfiguration.validators = exactlyOneOf("Invalid configuration", "configuration type");
exclusiveBetween(alertConfiguration.attributes.find((attr) => attr.name === "threshold").number, 0, 100);
for (const name of ["good_query", "total_query", "query"]) {
  const formula = requireAttr(slo, name).single_nested.attributes.find((attr) => attr.name === "formula").string;
  formula.description = replaceOrThrow(formula.description, "Defaults to `q1`.", 'Required in Terraform; set `formula = "q1"` for a single query.');
}
walkAttrs(slo.schema.attributes, (attr, kind, name) => {
  if (kind === "single_nested" && name === "fill" && attr.computed_optional_required === "computed") {
    attr.description = "Read-only; For event-SLOs, Tsuga always sets it to `zero`.";
  }
});
// Without a default, Terraform plans a change on every run for a time SLO that omits `fill`, as the children of `fill` are required.
const timeSloFill = ["time", "query", "queries", "fill"].reduce((parent, name) => {
  const attr = requireEntry(parent.attributes || parent.nested_object.attributes, "attribute", name);
  return attr[kindOf(attr)];
}, requireEntry(slo.schema.attributes, "attribute", "configuration").single_nested);
if (timeSloFill.computed_optional_required === "computed_optional") {
  timeSloFill.default = {
    custom: {
      imports: [
        {path: "github.com/hashicorp/terraform-plugin-framework/resource/schema/objectdefault"},
        {path: "github.com/hashicorp/terraform-plugin-framework/attr"},
        {path: "github.com/hashicorp/terraform-plugin-framework/types"},
      ],
      schema_definition:
        'objectdefault.StaticValue(types.ObjectValueMust(QueryQueriesFillValue{}.AttributeTypes(ctx), map[string]attr.Value{"mode": types.ObjectValueMust(QueryQueriesFillModeValue{}.AttributeTypes(ctx), map[string]attr.Value{"type": types.StringValue("null")})}))',
    },
  };
}
// An empty `group_by_fields` is read back as null (flattenAPIValue), so reject it.
walkAttrs(slo.schema.attributes, (attr, kind, name) => {
  if (kind === "list_nested" && name === "group_by_fields") {
    attr.validators = (attr.validators || []).map((v) => ({
      custom: {...v.custom, schema_definition: replaceOrThrow(v.custom.schema_definition, "SizeAtMost(7)", "SizeBetween(1, 7)")},
    }));
    walkAttrs(attr.nested_object.attributes, (inner, innerKind, innerName) => {
      if (innerKind === "list" && innerName === "fields") inner.description = replaceOrThrow(inner.description, "send one `groupBy` entry", "use one `group_by_fields` entry");
    });
  }
});
// Aggregate `field` and query `functions` keep the spec's bounds (empty allowed) for compatibility;
// flattenAPIValue reads `""` and `[]` back as null, so leave them out instead.

patchUnionResource(requireResource("dashboard"), "Visualization of telemetry data with customizable graphs and filters", ["tags", "time_preset"]);
// An SLO widget filter object that sets no filter is rejected, as it was when hand-written.
{
  const filters = requireAttr(requireResource("dashboard"), "graphs")
        .list_nested.nested_object.attributes.find((a) => a.name === "visualization")
        .single_nested.attributes.find((a) => a.name === "slo")
        .single_nested.attributes.find((a) => a.name === "filters").single_nested;
  filters.validators = [
    {
      custom: {
        imports: [{path: SHARED_VALIDATORS}],
        schema_definition: 'validators.AtLeastOneOf("Invalid filters", "filter")',
      },
    },
  ];
}
{
  const dashboard = requireResource("dashboard");
  const clusterIds = requireAttr(dashboard, "cluster_ids");
  const body = clusterIds[kindOf(clusterIds)];
  body.description = replaceOrThrow(body.description, "Mutually exclusive with `clusterId`. Omit both", "Omit it");
  let visualizationPatched = false;
  walkAttrs(dashboard.schema.attributes, (attr, kind, name) => {
    if (!attr.description || !/The `\w+` discriminator selects/.test(attr.description)) return;
    attr.description = attr.description.replace(/The `\w+` discriminator selects/, "Set exactly one block; it selects");
    if (name === "visualization") {
      attr.description += ' Example: `visualization = { note = { note = "Status" } }`.';
      visualizationPatched = true;
    }
  });
  if (!visualizationPatched) throw new Error("dashboard: `visualization` discriminator description not found");
}
// Only the dashboard's own tags are filled by the API, not the tag filters of its SLO widgets.
walkAttrs(requireAttr(requireResource("dashboard"), "graphs").list_nested.nested_object.attributes, (attr) => {
  if (attr.computed_optional_required === "computed_optional") attr.computed_optional_required = "optional";
});
// `precision` is a number or "max" (anyOf); codegen keeps only the string branch and its enum.
walkAttrs(requireResource("dashboard").schema.attributes, (attr, kind, name) => {
  if (name !== "precision") return;
  attr.validators = [
    {
      custom: {
        imports: [{path: "regexp"}, {path: "github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"}],
        schema_definition: 'stringvalidator.RegexMatches(regexp.MustCompile("^(0|[1-9][0-9]*|max)$"), "must be a number of decimals or max")',
      },
    },
  ];
});

const ROUTE_API_FILLED = ["tags", "keep_origin", "override_target", "replace_missing_by_empty", "replace_missing_by0", "samples"];
patchUnionResource(requireResource("metric_route"), "Metric route allowing to standardize metrics and enrich them with additional data", ROUTE_API_FILLED);
patchUnionResource(requireResource("route"), "Log route allowing to standardize logs and enrich them with additional data", ROUTE_API_FILLED);
patchUnionResource(requireResource("span_route"), "Span route allowing to standardize spans and enrich them with additional data", ROUTE_API_FILLED);
patchUnionResource(requireResource("rum_route"), "RUM route allowing to standardize RUM events and enrich them with additional data", ROUTE_API_FILLED);
patchUnionResource(requireResource("saml_config"), "SAML single sign-on configuration of the organization for a set of email domains", ["team_creation_enabled"]);

const datastoreConnection = requireResource("external_datastore_connection");
patchUnionResource(datastoreConnection, "Connection to an external database (BigQuery, PostgreSQL, MySQL or Databricks) that Tsuga queries with SQL from a cluster", []);
// The API never returns the password or client secret: they are sensitive here, and write-only in
// the resource's Schema method, as for tsuga_notification_integration.
for (const secretPath of ["postgres.password", "my_sql.password", "sql_server.password", "databricks.client_secret"]) {
  let attributes = requireAttr(datastoreConnection, "connection_params").single_nested.attributes;
  let attr;
  for (const name of secretPath.split(".")) {
    attr = requireEntry(attributes, "attribute", name);
    attributes = attr.single_nested?.attributes;
  }
  attr.string.sensitive = true;
}
// The API cannot change the database type; connectionTypeRequiresReplaceModifier lives in the resource package.
requireAttr(datastoreConnection, "connection_params").single_nested.plan_modifiers = planModifier("github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier", "connectionTypeRequiresReplaceModifier{}");
datastoreConnection.schema.attributes.push({
  name: "secrets_version",
  string: {
    computed_optional_required: "optional",
    description:
    "Secrets are write-only and never stored in state, so Terraform cannot detect when one changes. Set this to any new value after rotating a secret to have it sent again.",
  },
});
for (const name of ["metric_route", "route", "span_route", "rum_route"]) {
  walkAttrs(requireResource(name).schema.attributes, (attr, kind, attrName) => {
    if (attrName === "updated_at") attr.computed_optional_required = "computed";
  });
  rejectEmpty(requireResource(name), []);
}

const adaptiveRule = requireResource("adaptive_notification_rule");
patchNotificationRule(
  adaptiveRule,
  requireAttr(adaptiveRule, "fallback_target").single_nested.attributes,
  ["open_status", "closed_status", "monitor_ids", "slo_ids"],
);
// The provider always sends both lists, so omitting one clears it instead of keeping it as the API does.
requireAttr(adaptiveRule, "monitor_ids").list.description =
  "Monitors this rule reacts to. Only trace monitors and metric monitors over OTel span metrics are eligible. " +
  "Omitting this attribute removes all monitors from the rule. Set at least one monitor or SLO.";
requireAttr(adaptiveRule, "slo_ids").list.description =
  "SLOs this rule reacts to. Only SLOs over traces or OTel span metrics are eligible. " +
  "Omitting this attribute removes all SLOs from the rule. Set at least one monitor or SLO.";

// sensitive_data_scanner_rule: the rules are a fixed catalog, so `key` names the rule to manage and
// changing it manages another rule. The read-only details never change for a key.
const sdsRule = requireResource("sensitive_data_scanner_rule");
sdsRule.schema.description =
  "Activation and redaction of a sensitive data scanner rule on logs and on spans. The rules are a fixed catalog: " +
  "creating this resource takes over the settings of the existing rule, and destroying it resets them to the defaults " +
  "(disabled, no action).";
makeOptional(sdsRule, []);
const sdsKey = requireAttr(sdsRule, "key").string;
sdsKey.computed_optional_required = "required";
sdsKey.plan_modifiers = planModifier(STRING_PLAN_MODIFIER, "stringplanmodifier.RequiresReplace()");
for (const name of ["name", "category", "example", "regexp"]) {
  requireAttr(sdsRule, name).string.plan_modifiers = planModifier(STRING_PLAN_MODIFIER, "stringplanmodifier.UseStateForUnknown()");
}
for (const source of ["logs", "spans"]) {
  const config = requireEntry(requireAttr(sdsRule, source).single_nested.attributes, "attribute", "config").single_nested;
  config.validators = exactlyOneOf("Invalid config", "config type");
  const partialRedact = requireEntry(config.attributes, "attribute", "partial_redact").single_nested;
  const maskLength = requireEntry(partialRedact.attributes, "attribute", "mask_length");
  maskLength.int64 = {
    ...maskLength.number,
    validators: [
      {
        custom: {
          imports: [{path: "github.com/hashicorp/terraform-plugin-framework-validators/int64validator"}],
          schema_definition: "int64validator.AtLeast(0)",
        },
      },
    ],
  };
  delete maskLength.number;
}

// Not configuration: they would show as drift whenever a test starts or stops failing, or is edited elsewhere.
for (const {name, schema} of [...spec.resources, ...spec.datasources]) {
  if (!name.startsWith("synthetic_")) continue;
  schema.attributes = schema.attributes.filter((attr) => !["monitor_status", "created_at", "updated_at"].includes(attr.name));
}

// synthetic_variable and synthetic_secret are the non-secret and the secret variables of one API.
for (const name of ["synthetic_variable", "synthetic_secret"]) {
  const variable = requireResource(name);
  requireAttr(variable, "id").string.plan_modifiers = planModifier(STRING_PLAN_MODIFIER, "stringplanmodifier.UseStateForUnknown()");
  // The resource type already tells it.
  variable.schema.attributes = variable.schema.attributes.filter((attr) => attr.name !== "is_secret");
  // The API has no way to change the owner.
  requireAttr(variable, "owner").string.plan_modifiers = planModifier(STRING_PLAN_MODIFIER, "stringplanmodifier.RequiresReplace()");
}
requireResource("synthetic_variable").schema.description = "Variable that the synthetic tests of a team share, such as a base URL. Its value is stored in the state: use `tsuga_synthetic_secret` for a secret";
const syntheticSecret = requireResource("synthetic_secret");
syntheticSecret.schema.description = "Secret variable that the synthetic tests of a team share, such as a token. Its value is write-only: Tsuga never returns it and Terraform never stores it";
requireAttr(syntheticSecret, "value").string.sensitive = true;
syntheticSecret.schema.attributes.push({
  name: "secrets_version",
  string: {
    computed_optional_required: "optional",
    description:
    "The value is write-only and never stored in state, so Terraform cannot detect when it changes. Set this to any new value after rotating the secret to have it sent again.",
  },
});

// synthetic_test. The value of a secret variable is sensitive, which makes it write-only (crudResource).
const syntheticTest = requireResource("synthetic_test");
patchUnionResource(syntheticTest, "Synthetic test that sends HTTP requests from Tsuga locations on a schedule and alerts when they fail", ["tags"]);
// An update replaces the whole test and requires the tags, so leaving them out removes them.
requireAttr(syntheticTest, "tags").list_nested.default = {
  custom: {
    imports: [
      {path: "github.com/hashicorp/terraform-plugin-framework/resource/schema/listdefault"},
      {path: "github.com/hashicorp/terraform-plugin-framework/attr"},
      {path: "terraform-provider-tsuga/internal/resource_team"},
    ],
    schema_definition:
      "listdefault.StaticValue(types.ListValueMust(resource_team.TagsType{ObjectType: types.ObjectType{AttrTypes: resource_team.TagsValue{}.AttributeTypes(ctx)}}, []attr.Value{}))",
  },
};
walkAttrs(syntheticTest.schema.attributes, (attr, kind, name) => {
  if (name === "secret") requireEntry(attr.attributes, "attribute", "value").string.sensitive = true;
});
syntheticTest.schema.attributes.push({
  name: "secrets_version",
  string: {
    computed_optional_required: "optional",
    description:
    "The values of secret variables are write-only and never stored in state, so Terraform cannot detect when one changes. Set this to any new value after rotating a secret to have it sent again.",
  },
});

// The expanded OpenAPI spec (argv[3]) the generic steps below derive validators from, read along
// the create request body of every resource in generator_config.yml.
function createOperations() {
  const paths = {};
  let section = null;
  let resource = null;
  let operation = null;
  for (const line of fs.readFileSync("generator_config.yml", "utf8").split("\n")) {
    let m;
    if ((m = line.match(/^(\w+):$/))) section = m[1];
    else if (section === "resources" && (m = line.match(/^  (\w+):$/))) resource = m[1];
    else if ((m = line.match(/^    (\w+):$/))) operation = m[1];
    else if (section === "resources" && operation === "create" && (m = line.match(/^      path: (.+)$/))) paths[resource] = {path: m[1]};
    else if (section === "resources" && operation === "create" && (m = line.match(/^      method: (.+)$/))) paths[resource].method = m[1].toLowerCase();
  }
  return paths;
}

const apiSpec = JSON.parse(fs.readFileSync(process.argv[3], "utf8"));
const deref = (schema) =>
      schema?.$ref ? schema.$ref.replace(/^#\//, "").split("/").reduce((node, part) => node[part], apiSpec) : schema;
const nonNull = (schema) => deref(schema?.anyOf ? schema.anyOf.find((s) => s.type !== "null") : schema);
const snakeCase = (name) => name.replace(/[A-Z]/g, (c) => "_" + c.toLowerCase());
const propertyFor = (schema, name) => {
  const properties = nonNull(schema)?.properties || {};
  const key = Object.keys(properties).find((k) => snakeCase(k) === name);
  return key && nonNull(properties[key]);
};

// custom_role. The spec cannot express that `assets` is a map keyed by resource type (it is a closed
// object, which codegen would turn into one attribute per type with the hyphens stripped), that
// the order of team_ids and telemetry is irrelevant, or that dropping description or
// telemetry_query from the config clears them rather than keeping the stored value.
function listToSet(attr) {
  attr.set = attr.list;
  delete attr.list;
  attr.set.validators = (attr.set.validators || [])
    .filter((v) => !v.custom.schema_definition.includes("UniqueValues"))
    .map((v) => ({
      custom: {
        imports: v.custom.imports.map((i) => ({path: i.path.replace("listvalidator", "setvalidator")})),
        schema_definition: v.custom.schema_definition.replaceAll("listvalidator.", "setvalidator."),
      },
    }));
}

const customRole = requireResource("custom_role");
requireAttr(customRole, "id").string.plan_modifiers = planModifier(
  STRING_PLAN_MODIFIER,
  "stringplanmodifier.UseStateForUnknown()",
);
requireAttr(customRole, "description").string.computed_optional_required = "optional";
requireAttr(customRole, "telemetry_query").list_nested.computed_optional_required = "optional";
for (const name of ["team_ids", "telemetry"]) {
  listToSet(requireAttr(customRole, name));
}
// team_ids is only set for the specific and all-except scopes; the response omits it otherwise.
requireAttr(customRole, "team_ids").set.computed_optional_required = "optional";
const assets = requireAttr(customRole, "assets");
const assetLevels = Object.fromEntries(
  Object.entries(
    JSON.parse(fs.readFileSync(process.argv[3], "utf8")).paths["/v1/custom-roles"].post.requestBody.content["application/json"].schema
      .properties.assets.properties,
  ).map(([assetType, property]) => [assetType, property.enum]),
);
const assetsSchema = JSON.parse(fs.readFileSync(process.argv[3], "utf8")).paths["/v1/custom-roles"].post.requestBody.content["application/json"].schema.properties.assets;
const stringSlice = (values) => `[]string{${values.map((v) => JSON.stringify(v)).join(", ")}}`;
const readOnlyAssetTypes = Object.keys(assetLevels).filter((t) => assetLevels[t].join() === "read");
const mapValidator = (definition) => ({
  custom: {
    imports: [
      {path: "github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"},
      {path: "github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"},
    ],
    schema_definition: definition,
  },
});
assets.map = {
  computed_optional_required: "required",
  element_type: {string: {}},
  description: assets.single_nested.description,
  validators: [
    mapValidator(`mapvalidator.KeysAre(stringvalidator.OneOf(${Object.keys(assetLevels).map((t) => JSON.stringify(t)).join(", ")}))`),
    mapValidator('mapvalidator.ValueStringsAre(stringvalidator.OneOf("read", "write"))'),
    // requiredAssets and readOnlyAssets (validators.go) check the spec's required keys, and reject `write` on the types the spec only allows `read` on.
    {
      custom: {
        imports: [{path: "github.com/hashicorp/terraform-plugin-framework/schema/validator"}],
        schema_definition: `validator.Map(requiredAssets(${stringSlice(assetsSchema.required)}))`,
      },
    },
    {
      custom: {
        imports: [{path: "github.com/hashicorp/terraform-plugin-framework/schema/validator"}],
        schema_definition: `validator.Map(readOnlyAssets(${stringSlice(readOnlyAssetTypes)}))`,
      },
    },
  ],
};
delete assets.single_nested;

// tfplugingen emits neither the item constraints of list and set attributes nor format-based
// string checks. Each is derived from the spec: item enums, item lengths, an item pattern that only
// excludes one literal (`^(?!\*$)`, which Go's regexp cannot compile), bounded numbers and the
// `kebab-case` format.
const ELEMENT_TYPES = {
  string: {pkg: "stringvalidator", each: "ValueStringsAre"},
  int64: {pkg: "int64validator", each: "ValueInt64sAre"},
};
const literal = (value) => (typeof value === "string" ? JSON.stringify(value) : String(value));
const KEBAB_CASE = {
  imports: [{path: "regexp"}, {path: "github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"}],
  schema_definition:
  'stringvalidator.RegexMatches(regexp.MustCompile("^[a-z0-9]+(-[a-z0-9]+)*$"), "must be kebab-case: lowercase letters, digits and single hyphens")',
};

// String patterns, item bounds and half-open number bounds are only checked for tsuga_dashboard,
// which the hand-written validators used to cover.
let withPatterns = false;

function itemRules(items) {
  const rules = [];
  if (items.enum) rules.push(`OneOf(${items.enum.map(literal).join(", ")})`);
  if (items.minLength !== undefined && items.maxLength !== undefined) rules.push(`LengthBetween(${items.minLength}, ${items.maxLength})`);
  else if (items.minLength !== undefined) rules.push(`LengthAtLeast(${items.minLength})`);
  else if (items.maxLength !== undefined) rules.push(`LengthAtMost(${items.maxLength})`);
  if (withPatterns && items.minimum !== undefined && items.maximum !== undefined) rules.push(`Between(${items.minimum}, ${items.maximum})`);
  const excluded = items.pattern?.match(/^\^\(\?!(.+)\$\)$/);
  if (excluded) rules.push(`NoneOf(${JSON.stringify(excluded[1].replace(/\\(.)/g, "$1"))})`);
  return rules;
}


function addSpecValidators(attributes = [], schema) {
  for (const attr of attributes) {
    const kind = kindOf(attr);
    const prop = propertyFor(schema, attr.name);
    if (!prop) continue;
    if (kind === "list" || kind === "set") {
      const handler = ELEMENT_TYPES[Object.keys(attr[kind].element_type)[0]];
      const rules = handler ? itemRules(nonNull(prop.items) || {}) : [];
      if (rules.length) {
        const pkg = `${kind}validator`;
        attr[kind].validators = [
          ...(attr[kind].validators || []),
          {
            custom: {
              imports: [
                {path: `github.com/hashicorp/terraform-plugin-framework-validators/${pkg}`},
                {path: `github.com/hashicorp/terraform-plugin-framework-validators/${handler.pkg}`},
              ],
              schema_definition: `${pkg}.${handler.each}(${rules.map((rule) => `${handler.pkg}.${rule}`).join(", ")})`,
            },
          },
        ];
      }
    } else if (kind === "number" && prop.minimum !== undefined && prop.maximum !== undefined) {
      // The framework has no bounds validator for numbers, only for float64.
      attr.float64 = {
        ...attr.number,
        validators: [
          ...(attr.number.validators || []),
          {
            custom: {
              imports: [{path: "github.com/hashicorp/terraform-plugin-framework-validators/float64validator"}],
              schema_definition: `float64validator.Between(${prop.minimum}, ${prop.maximum})`,
            },
          },
        ],
      };
      delete attr.number;
    } else if (kind === "number" && withPatterns && (prop.minimum !== undefined) !== (prop.maximum !== undefined)) {
      const rule = prop.minimum !== undefined ? `AtLeast(${prop.minimum})` : `AtMost(${prop.maximum})`;
      attr.float64 = {
        ...attr.number,
        validators: [
          ...(attr.number.validators || []),
          {
            custom: {
              imports: [{path: "github.com/hashicorp/terraform-plugin-framework-validators/float64validator"}],
              schema_definition: `float64validator.${rule}`,
            },
          },
        ],
      };
      delete attr.number;
    } else if (kind === "string" && prop.format === "kebab-case") {
      attr.string.validators = [...(attr.string.validators || []), {custom: KEBAB_CASE}];
    } else if (kind === "string" && withPatterns && prop.pattern && !/\(\?[!=<]/.test(prop.pattern)) {
      const compiled = `regexp.MustCompile(${JSON.stringify(prop.pattern)})`;
      // tfplugingen already emits the pattern for some strings.
      if ((attr.string.validators || []).some((v) => v.custom?.schema_definition?.includes(compiled))) continue;
      attr.string.validators = [
        ...(attr.string.validators || []),
        {
          custom: {
            imports: [{path: "regexp"}, {path: "github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"}],
            schema_definition: `stringvalidator.RegexMatches(${compiled}, ${JSON.stringify(`must match ${prop.pattern}`)})`,
          },
        },
      ];
    } else if (kind === "single_nested") {
      addSpecValidators(attr.single_nested.attributes, prop);
    } else if (kind === "list_nested") {
      addSpecValidators(attr.list_nested.nested_object.attributes, nonNull(prop.items));
    }
  }
}

for (const [name, {path: apiPath, method}] of Object.entries(createOperations())) {
  const body = apiSpec.paths[apiPath][method].requestBody.content["application/json"].schema;
  withPatterns = name === "dashboard";
  addSpecValidators(requireResource(name).schema.attributes, body);
}
withPatterns = false;

// The API limits these strings in characters; LengthBetween counts bytes.
tagPolicy.schema = JSON.parse(JSON.stringify(tagPolicy.schema).replaceAll("stringvalidator.LengthBetween(", "stringvalidator.UTF8LengthBetween("));

// The API's numbers are JSON numbers, not arbitrary-precision: the generated schemas use float64.
for (const name of ["monitor", "slo", "dashboard", "rum_route"]) {
  walkAttrs(requireResource(name).schema.attributes, (attr, kind, name, holder) => {
    if (kind === "number") {
      holder.float64 = holder.number;
      delete holder.number;
    } else if (attr.element_type?.number) {
      attr.element_type = {float64: attr.element_type.number};
    }
  });
}

// Data sources.
const datasourcePaths = Object.fromEntries(
  [...fs.readFileSync("generator_config.yml", "utf8").split(/^resources:/m)[0].matchAll(/^  (\w+):\n    read:\n      path: (\S+)/gm)]
    .map(([, name, apiPath]) => [name, apiPath]),
);
const LIMIT_OFFSET_DESCRIPTION =
  "Omit both `limit` and `offset` to read every page. Setting either one reads a single page (the API default `limit` is 100).";
for (const ds of spec.datasources) {
  walkAttrs(ds.schema.attributes, (body, kind, name, holder) => {
    // camelCase of the API's p90ProcessingMs would otherwise give p90processing_ms.
    if (name === "p90processing_ms") holder.name = "p90_processing_ms";
    // Closed objects keyed by resource type, as the resources have them (the hyphens would be stripped).
    if (kind === "single_nested" && (name === "assets" || name === "permissions")) {
      holder.map = {
        computed_optional_required: body.computed_optional_required,
        element_type: {string: {}},
        description: name === "assets" ? assets.map.description : permissions.map.description,
      };
      delete holder.single_nested;
    }
    if (body.description && /The `\w+` discriminator selects/.test(body.description)) {
      body.description = body.description.replace(/The `\w+` discriminator selects/g, "The one populated block selects");
    }
  });
  for (const attr of ds.schema.attributes) {
    if (attr.name === "limit" || attr.name === "offset") attr[kindOf(attr)].description = LIMIT_OFFSET_DESCRIPTION;
    // The order of the items is the API's: a set would also drop duplicates.
    if (attr.name === ds.name && attr.set_nested) {
      attr.list_nested = attr.set_nested;
      delete attr.set_nested;
    }
  }
  // An object that has a name and a GET list can be selected by either: internal/provider/api_data_source.go finds
  // the id in the list. `team` is hand-written, and set above.
  const listPath = datasourcePaths[ds.name].replace(/\/\{id\}$/, "");
  const name = ds.schema.attributes.find((attr) => attr.name === "name");
  if (name && ds.name !== "team" && listPath !== datasourcePaths[ds.name] && Object.values(datasourcePaths).includes(listPath)) {
    const id = ds.schema.attributes.find((attr) => attr.name === "id");
    id.string.computed_optional_required = name.string.computed_optional_required = "computed_optional";
    id.string.description = `${id.string.description.replace(/ Use the `id` returned by .*/, "")} Set either \`id\` or \`name\`.`;
    name.string.description = `${name.string.description || "Name of the object."} Set it instead of \`id\` to look the object up by its exact name, which must match a single object.`;
  }
}

// gofmt rejects raw non-ASCII such as U+FEFF in generated Go; the spec's patterns put it inside string literals, where \u escapes are equivalent.
const escapeNonAscii = (key, value) =>
      key === "schema_definition" && typeof value === "string"
      ? value.replace(/[^\x00-\x7f]/g, (c) => `\\u${c.charCodeAt(0).toString(16).padStart(4, "0")}`)
      : value;
fs.writeFileSync(specPath, JSON.stringify(spec, escapeNonAscii, 2) + "\n");
