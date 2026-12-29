#!/usr/bin/env node

/**
 * tfplugingen-openapi skips `oneOf` ("schema composition is currently not
 * supported"). This rewrites the discriminated `oneOf` schemas of the resources
 * listed in RULES into plain objects, so the generator sees them. Each rule
 * reshapes the request bodies and the response schema of one resource; every
 * other resource is left untouched.
 *
 * A discriminated oneOf becomes an object with one optional property per
 * variant, keyed by the discriminator value (hyphens become underscores). The
 * discriminator property itself is dropped from request variants, and kept in
 * response variants, where the generator makes it computed.
 */
const fs = require("fs");

if (process.argv.length < 3) {
  console.error("Usage: expand-oneof.js <openapi.json>");
  process.exit(1);
}

const spec = JSON.parse(fs.readFileSync(process.argv[2], "utf8"));

function deref(schema) {
  if (!schema.$ref) return schema;
  return schema.$ref
    .replace(/^#\//, "")
    .split("/")
    .reduce((node, part) => node[part], spec);
}

const snake = (key) => key.replaceAll("-", "_");

// [spec name, variant clone, discriminator] for each variant of a discriminated oneOf.
function variants(schema) {
  const {propertyName, mapping} = schema.discriminator;
  return schema.oneOf.map((raw) => {
    const variant = structuredClone(deref(raw));
    const mapped = Object.keys(mapping || {}).find((key) => mapping[key] === raw.$ref);
    return [mapped || variant.properties[propertyName].enum[0], variant, propertyName];
  });
}

function deleteKeys(schema, ...names) {
  schema.required = (schema.required || []).filter((name) => !names.includes(name));
  for (const name of names) delete schema.properties[name];
  return schema;
}

function rename(schema, from, to) {
  schema.properties[to] = schema.properties[from];
  delete schema.properties[from];
  schema.required = (schema.required || []).map((name) => (name === from ? to : name));
  return schema;
}

// An object with one optional property per variant.
function expandOneOf(schema, {keepDiscriminator = false} = {}) {
  const properties = {};
  for (const [name, variant, discriminator] of variants(schema)) {
    properties[snake(name)] = keepDiscriminator ? variant : deleteKeys(variant, discriminator);
  }
  return {type: "object", properties};
}

// A schema may be inlined this many times along one path, which bounds recursive schemas.
const MAX_REF_NESTING = 5;

// expandOneOf applied recursively: every discriminated oneOf below `schema` (itself included),
// through properties, items and anyOf, becomes an object of optional variant blocks; the
// discriminator is dropped. Refs are inlined. Past MAX_REF_NESTING, a schema is cut, and so is
// whatever requires it (a union drops the variant).
function expandDeep(schema, refs = [], unionPattern = null) {
  if (schema.$ref) {
    refs = [...refs, schema.$ref];
    if (refs.filter((ref) => ref === schema.$ref).length > MAX_REF_NESTING) return null;
  }
  const node = structuredClone(deref(schema));
  if (node.oneOf && node.discriminator && unionPattern && node.oneOf.every((raw) => unionPattern.test(raw.$ref || ""))) {
    return unionDeep(node, refs, unionPattern);
  }
  if (node.oneOf && node.discriminator) {
    const properties = {};
    for (const [key, variant, discriminator] of variants(node)) {
      const expanded = expandDeep(deleteKeys(variant, discriminator), refs, unionPattern);
      if (expanded) properties[snake(key)] = expanded;
    }
    return {type: "object", ...(node.description && {description: node.description}), properties};
  }
  // An undiscriminated oneOf that only constrains declared properties (threshold markers) adds nothing to the schema.
  if (node.oneOf && node.properties) delete node.oneOf;
  for (const [name, property] of Object.entries(node.properties || {})) {
    const expanded = expandDeep(property, refs, unionPattern);
    if (expanded) node.properties[name] = expanded;
    else if ((node.required || []).includes(name)) return null;
    else delete node.properties[name];
  }
  if (node.items && !(node.items = expandDeep(node.items, refs, unionPattern))) return null;
  for (const key of ["anyOf", "oneOf"]) mergeEnums(node, key);
  if (node.anyOf) node.anyOf = node.anyOf.map((s) => expandDeep(s, refs, unionPattern)).filter(Boolean);
  return node;
}

// tfplugingen reads a union of enums of one type (the data normalizer `base`: 1000 or 1024) as an
// unsupported multi-type and skips the whole resource. Such a union becomes one enum of all the values.
const ENUM_KEYS = new Set(["type", "enum", "description", "title"]);
function mergeEnums(node, key) {
  const members = (node[key] || []).map(deref);
  const same = (m) => m.type && m.enum && m.type === members[0].type && Object.keys(m).every((k) => ENUM_KEYS.has(k));
  if (!members.length || !members.every(same)) return;
  delete node[key];
  Object.assign(node, {type: members[0].type, enum: [...new Set(members.flatMap((m) => m.enum))]});
}

// unionOneOf for a union nested in expandDeep: the enum lists every discriminator value the variants
// accept (a variant may serve several), and variant properties are expanded; those required by all
// variants stay required.
function unionDeep(node, refs, unionPattern) {
  const {propertyName} = node.discriminator;
  const values = [];
  const properties = {};
  let description;
  for (const [, variant] of variants(node)) {
    const discriminator = variant.properties[propertyName];
    values.push(...discriminator.enum);
    description ||= discriminator.description;
    const expanded = expandDeep(deleteKeys(variant, propertyName), refs, unionPattern);
    if (expanded) Object.assign(properties, expanded.properties);
  }
  return {
    type: "object",
    ...(node.description && {description: node.description}),
    required: [propertyName],
    properties: {[propertyName]: {type: "string", enum: [...new Set(values)]}, ...properties},
  };
}

// One object with the discriminator as a required enum and the union of the variants' properties.
function unionOneOf(schema) {
  const {propertyName} = schema.discriminator;
  const list = variants(schema);
  const values = list.map(([name]) => name);
  const requires = (variant) => {
    const names = (variant.required || []).filter((name) => name !== propertyName);
    return names.length ? ` Requires ${names.map((name) => `\`${name.replace(/[A-Z]/g, (c) => "_" + c.toLowerCase())}\``).join(", ")}.` : "";
  };
  const description = list
        .map(([, variant], i) => variant.properties[propertyName].description && `\`${values[i]}\`: ${variant.properties[propertyName].description}${requires(variant)}`)
        .filter(Boolean)
        .join(" ");
  const properties = {[propertyName]: {type: "string", enum: values, ...(description && {description})}};
  for (const [, variant] of list) Object.assign(properties, deleteKeys(variant, propertyName).properties);
  return {type: "object", description: schema.description, required: [propertyName], properties};
}

// A notification target: one block per integration in its config, each keeping its `renotify`.
function reshapeNotificationTarget(target, role) {
  const config = expandOneOf(target.properties.config, {keepDiscriminator: role === "response"});
  for (const block of Object.values(config.properties)) {
    if (block.properties.renotifyConfig) rename(block, "renotifyConfig", "renotify");
  }
  config.required = [];
  target.properties.config = config;
}

const RULES = [
  // tsuga_cloud_account: connectionSettings variants become top-level blocks;
  // cloudType and cloudAccountId are derived from them, so they are response-only.
  {
    requests: [["/v1/inventory/cloud-accounts", "post"]],
    apply(body) {
      const blocks = expandOneOf(body.properties.connectionSettings);
      deleteKeys(body, "connectionSettings", "cloudType", "cloudAccountId");
      Object.assign(body.properties, blocks.properties);
    },
  },

  // tsuga_notification_rule: teamsFilter becomes one object with a `type` enum and the union of
  // the variants' properties. Each target config gets one block per integration, each keeping its
  // own `renotifyConfig` (a shared `$ref` schema).
  {
    requests: [
      ["/v1/notification-rules", "post"],
      ["/v1/notification-rules/{id}", "put"],
    ],
    responses: [["/v1/notification-rules/{id}", "get"]],
    apply(rule, role) {
      rule.properties.teamsFilter = unionOneOf(rule.properties.teamsFilter);
      reshapeNotificationTarget(rule.properties.targets.items, role);
    },
  },

  // tsuga_custom_role: teamScope becomes one object with a `type` enum and the union of the variants' properties.
  {
    requests: [
      ["/v1/custom-roles", "post"],
      ["/v1/custom-roles/{id}", "put"],
    ],
    responses: [["/v1/custom-roles/{id}", "get"]],
    apply(role) {
      role.properties.teamScope = unionOneOf(role.properties.teamScope);
    },
  },

  // tsuga_notification_integration: setting becomes one block per integration. The webhook's
  // authentication does the same, and its payloadTemplate becomes one object with a `type` enum
  // and a `value` string: the spec types `value` as a free-form object, which tfplugingen cannot
  // map, so the provider carries it as a JSON-encoded string. Responses carry no discriminator on
  // these blocks either.
  {
    requests: [
      ["/v1/notification-integrations", "post"],
      ["/v1/notification-integrations/{id}", "put"],
    ],
    responses: [["/v1/notification-integrations/{id}", "get"]],
    apply(integration) {
      const setting = expandOneOf(integration.properties.setting);
      const webhook = setting.properties.webhook.properties;
      webhook.authentication = expandOneOf(webhook.authentication);
      webhook.payloadTemplate = unionOneOf(webhook.payloadTemplate);
      webhook.payloadTemplate.properties.value = {type: "string"};
      webhook.payloadTemplate.required.push("value");
      integration.properties.setting = setting;
    },
  },

  // tsuga_notification_silence: teamsFilter becomes one object with a `type` enum and the union of
  // the variants' properties; schedule gets one block per type.
  {
    requests: [
      ["/v1/notification-silences", "post"],
      ["/v1/notification-silences/{id}", "put"],
    ],
    responses: [["/v1/notification-silences/{id}", "get"]],
    apply(silence) {
      silence.properties.teamsFilter = unionOneOf(silence.properties.teamsFilter);
      silence.properties.schedule = expandOneOf(silence.properties.schedule);
    },
  },

  // tsuga_tag_policy: configuration gets one block per type.
  {
    requests: [
      ["/v1/tag-policies", "post"],
      ["/v1/tag-policies/{id}", "put"],
    ],
    responses: [["/v1/tag-policies/{id}", "get"]],
    apply(policy) {
      policy.properties.configuration = expandOneOf(policy.properties.configuration);
    },
  },

  // tsuga_adaptive_notification_rule: the fallback target is one notification target.
  {
    requests: [
      ["/v1/adaptive-notification-rules", "post"],
      ["/v1/adaptive-notification-rules/{id}", "put"],
    ],
    responses: [["/v1/adaptive-notification-rules/{id}", "get"]],
    apply(rule, role) {
      reshapeNotificationTarget(rule.properties.fallbackTarget, role);
    },
  },

  // tsuga_monitor: configuration (and the aggregate and function unions inside it) gets one block
  // per type. The API computes the anomaly condition type, so it is not required.
  {
    requests: [
      ["/v1/monitors", "post"],
      ["/v1/monitors/{id}", "put"],
    ],
    responses: [["/v1/monitors/{id}", "get"]],
    apply(monitor) {
      const configuration = expandDeep(monitor.properties.configuration);
      for (const [key, variant] of Object.entries(configuration.properties)) {
        if (key.startsWith("anomaly_") && variant.properties.condition) {
          variant.properties.condition.required = variant.properties.condition.required.filter((name) => name !== "conditionType");
        }
      }
      monitor.properties.configuration = configuration;
    },
  },

  // tsuga_metric_route: each processor, and its params, get one block per type.
  {
    requests: [
      ["/v1/metrics/routes", "post"],
      ["/v1/metrics/routes/{id}", "put"],
    ],
    responses: [["/v1/metrics/routes/{id}", "get"]],
    apply(route) {
      route.properties.processors = expandDeep(route.properties.processors);
    },
  },

  // tsuga_route: as tsuga_metric_route, with the processors declared as an anyOf discriminated by
  // `type`, and split branches holding processors again, which expandDeep cuts at MAX_REF_NESTING.
  {
    requests: [
      ["/v1/routes", "post"],
      ["/v1/routes/{id}", "put"],
    ],
    responses: [["/v1/routes/{id}", "get"]],
    apply(route) {
      for (const name of ["InputProcessor", "OutputProcessor"]) {
        const processor = spec.components.schemas[name];
        if (processor.anyOf) {
          processor.oneOf = processor.anyOf;
          processor.discriminator = {propertyName: "type"};
          delete processor.anyOf;
        }
      }
      route.properties.processors = expandDeep(route.properties.processors);
    },
  },

  // tsuga_span_route and tsuga_rum_route: as tsuga_route.
  ...[
    ["/v1/spans/routes", ["InputSpansProcessor", "OutputSpansProcessor"]],
    ["/v1/rum/routes", ["InputRumProcessor", "OutputRumProcessor"]],
  ].map(([base, names]) => ({
    requests: [
      [base, "post"],
      [`${base}/{id}`, "put"],
    ],
    responses: [[`${base}/{id}`, "get"]],
    apply(route) {
      for (const name of names) {
        const processor = spec.components.schemas[name];
        if (processor.anyOf) {
          processor.oneOf = processor.anyOf;
          processor.discriminator = {propertyName: "type"};
          delete processor.anyOf;
        }
      }
      route.properties.processors = expandDeep(route.properties.processors);
    },
  })),

  // tsuga_saml_config: jitConfig gets one block per type; its default global role is one object
  // with a `type` enum and the custom role id. `provider` is a Terraform meta-argument, so the
  // attribute is `identity_provider`.
  {
    requests: [
      ["/v1/saml-configs", "post"],
      ["/v1/saml-configs/{id}", "put"],
    ],
    responses: [["/v1/saml-configs/{id}", "get"]],
    apply(config) {
      config.properties.jitConfig = expandDeep(config.properties.jitConfig, [], /UserRole(BuiltIn|Custom)$/);
      rename(config, "provider", "identityProvider");
    },
  },

  // tsuga_sensitive_data_scanner_rule: the config of logs and of spans gets one block per type.
  {
    requests: [["/v1/sensitive-data-scanner-rules/{key}", "put"]],
    responses: [
      ["/v1/sensitive-data-scanner-rules/{key}", "get"],
      ["/v1/sensitive-data-scanner-rules/{key}", "put"],
    ],
    apply(rule) {
      for (const source of ["logs", "spans"]) {
        rule.properties[source].properties.config = expandDeep(rule.properties[source].properties.config);
      }
    },
  },

  // tsuga_external_datastore_connection: connectionParams, and the BigQuery auth inside it, get one block per type.
  {
    requests: [
      ["/v1/external-datastore-connections", "post"],
      ["/v1/external-datastore-connections/{id}", "put"],
    ],
    responses: [["/v1/external-datastore-connections/{id}", "get"]],
    apply(connection) {
      connection.properties.connectionParams = expandDeep(connection.properties.connectionParams);
    },
  },

  // tsuga_slo: the configuration, and the unions inside it and inside the alerts, get one block per type.
  {
    requests: [
      ["/v1/slos", "post"],
      ["/v1/slos/{id}", "put"],
    ],
    responses: [["/v1/slos/{id}", "get"]],
    apply(slo) {
      slo.properties = expandDeep(slo).properties;
      // An alert's burn-rate and threshold variants each hold one number: they become that number.
      const {properties} = slo.properties.alerts.items.properties.configuration;
      for (const [name, variant] of Object.entries(properties)) {
        properties[name] = variant.properties[name.replace(/_(.)/g, (_, c) => c.toUpperCase())];
      }
    },
  },

  // tsuga_dashboard: every discriminated union below the body gets one block per type (the
  // visualization, its queries' aggregates...), except the normalizers, axis bounds and scales and
  // query functions, which are one object with a `type` enum and the union of the variants' properties.
  {
    requests: [
      ["/v1/dashboards", "post"],
      ["/v1/dashboards/{id}", "put"],
    ],
    responses: [["/v1/dashboards/{id}", "get"]],
    apply(dashboard) {
      dashboard.properties = expandDeep(dashboard, [], /(DataNormalizer|Function|AxisBound|AxisScale)/).properties;
    },
  },

  // tsuga_synthetic_variable and tsuga_synthetic_secret share these endpoints: the resource tells
  // whether the value is secret, so isSecret is not theirs to set (synthetic_variable_resource.go).
  {
    requests: [
      ["/v1/synthetic-variables", "post"],
      ["/v1/synthetic-variables/{id}", "patch"],
    ],
    apply(variable) {
      delete variable.properties.isSecret;
      variable.required = (variable.required || []).filter((name) => name !== "isSecret");
    },
  },
  // A read returns one of two shapes, with or without the value.
  {
    responses: [["/v1/synthetic-variables/{id}", "get"]],
    apply(variable) {
      const shapes = variable.anyOf.map(deref);
      const properties = Object.assign({}, ...shapes.map((shape) => structuredClone(shape.properties)));
      delete properties.isSecret.enum;
      const required = Object.keys(properties).filter((name) => shapes.every((shape) => shape.required.includes(name)));
      delete variable.anyOf;
      Object.assign(variable, {type: "object", required, properties});
    },
  },
  // tsuga_synthetic_test: steps, their auth and the variables get one block per type. The
  // scheduling, each output and its parser are one object with the discriminator as an enum and the
  // union of the variants' properties: their discriminator values hold underscores (`json_path`),
  // which the block names of a union cannot carry (they stand for hyphens), and one output variant
  // serves two sources.
  {
    requests: [
      ["/v1/synthetic-tests", "post"],
      ["/v1/synthetic-tests/{id}", "put"],
    ],
    responses: [["/v1/synthetic-tests/{id}", "get"]],
    apply(test) {
      test.properties.scheduling = unionOneOf(test.properties.scheduling);
      for (const step of test.properties.steps.items.oneOf.map(deref)) {
        const outputs = step.properties.outputs;
        for (const output of outputs.items.oneOf.map(deref)) {
          if (output.properties.parser) output.properties.parser = unionOneOf(output.properties.parser);
        }
        outputs.items = unionDeep(outputs.items, [], null);
        outputs.items.required.push("name");
      }
      test.properties.steps = expandDeep(test.properties.steps);
      // A local variable is a `local` block, or a `secret` one when isSecret: the provider never
      // stores the value of that one (flattenSecretVariables in api_value.go). A read lists the local
      // shapes with and without their value, undiscriminated.
      const variable = test.properties.variables.items;
      const shapes = (variable.oneOf || variable.anyOf).map(deref);
      const ofType = (type) => shapes.filter((shape) => shape.properties.type.enum[0] === type);
      const block = (type, shape) => {
        const {isSecret, ...properties} = structuredClone(shape.properties);
        properties.type = {type: "string", enum: [type]};
        // The API's description tells how to keep a value on an update, which the provider never does.
        if (properties.value) properties.value.description = "Value of the variable.";
        return {type: "object", required: Object.keys(properties), properties};
      };
      const local = ofType("local").find((shape) => shape.properties.value);
      const secret = ofType("local").find((shape) => !shape.properties.value) || local;
      test.properties.variables.items = {
        oneOf: [block("local", local), block("secret", secret), ...ofType("global")],
        discriminator: {propertyName: "type"},
      };
      test.properties.variables = expandDeep(test.properties.variables);
    },
  },
];

const seen = new Set();
for (const rule of RULES) {
  const targets = [
    ...(rule.requests || []).map(([path, method]) => ["request", spec.paths[path][method].requestBody.content["application/json"].schema]),
    ...(rule.responses || []).map(([path, method]) => ["response", deref(spec.paths[path][method].responses["200"].content["application/json"].schema)]),
  ];
  for (const [role, target] of targets) {
    if (seen.has(target)) continue;
    seen.add(target);
    rule.apply(target, role);
  }
}

process.stdout.write(JSON.stringify(spec, null, 2));
