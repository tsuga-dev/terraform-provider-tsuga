#!/usr/bin/env node

/**
 * Moves inline schemas of public-open-api.json into named component schemas,
 * in place, so oapi-codegen generates named Go types for them.
 *
 * The hand-written provider code uses these types, but the published spec
 * declares the schemas inline on every parent. Each EXTRACTIONS entry names a
 * component schema, the parent schemas (by name pattern) and the property that
 * holds the inline schema. All inline copies must be identical: the first
 * becomes components.schemas[name] and every copy becomes a $ref to it.
 *
 * Idempotent: when the named schema already exists (from an earlier run or
 * from the published spec), the remaining inline copies must equal it, and the
 * file is left untouched when nothing changes. Fails when neither the named
 * schema nor an inline copy is found, as the provider would not compile.
 */
const fs = require("fs");
const {isDeepStrictEqual} = require("util");

const EXTRACTIONS = [
  // renotifyConfig of the notification rule targets, used by internal/provider/notification_rule_target.go.
  {name: "RenotifyConfig", title: "RenotifyConfig", parents: /^RuleTargetConfig/, property: "renotifyConfig"},
  {name: "InputRenotifyConfig", title: "RenotifyConfig", parents: /^RuleTargetInput/, property: "renotifyConfig"},
];

function fail(message) {
  console.error(`extract-schemas.js: ${message}`);
  process.exit(1);
}

if (process.argv.length < 3) {
  fail("Usage: extract-schemas.js <openapi.json>");
}

const specPath = process.argv[2];
const spec = JSON.parse(fs.readFileSync(specPath, "utf8"));
const schemas = spec.components.schemas;
let changed = false;

for (const {name, title, parents, property} of EXTRACTIONS) {
  const owners = Object.entries(schemas)
        .filter(([parentName, parent]) => parents.test(parentName) && parent.properties?.[property])
        .map(([parentName, parent]) => ({parentName, properties: parent.properties}));
  const inline = owners.filter(({properties}) => !properties[property].$ref);

  if (!schemas[name]) {
    if (inline.length === 0) {
      fail(`no inline ${property} found on schemas matching ${parents} and no ${name} schema in ${specPath}`);
    }
    schemas[name] = {...inline[0].properties[property], title};
    changed = true;
  }

  const {title: _, ...expected} = schemas[name];
  for (const {parentName, properties} of inline) {
    const {title: __, ...actual} = properties[property];
    if (!isDeepStrictEqual(actual, expected)) {
      fail(`${parentName}.${property} differs from the ${name} schema, update EXTRACTIONS in ${__filename}`);
    }
    properties[property] = {$ref: `#/components/schemas/${name}`};
    changed = true;
  }
}

if (changed) {
  fs.writeFileSync(specPath, JSON.stringify(spec, null, 2) + "\n");
}
