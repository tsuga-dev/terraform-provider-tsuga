#!/usr/bin/env node

/**
 * Rewrites the `data_sources:` block of generator_config.yml (the `resources:` block is left as is)
 * from public-open-api.json: every GET that is a by-id read (`/x/{id}`) or a list read (`/x`) of a
 * tag not ignored in tools/api-coverage-ignore.json, minus its excluded endpoints. A GET of any
 * other shape, ignored by neither list, fails: decide to model it or to exclude it.
 *
 * `team` and `user` are hand-written data sources and keep fixed entries.
 */
const fs = require("fs");
const path = require("path");

const HAND_WRITTEN = {team: "/v1/teams/{id}", user: "/v1/users/{id}"};

// Names the path gets wrong, keyed by the path without its version prefix and trailing placeholder.
const NAME_OVERRIDES = {
  "metrics/routes": "metric_routes",
  "spans/routes": "span_routes",
  "rum/routes": "rum_routes",
  "public-tokens": "rum_public_tokens",
  "inventory/cloud-accounts": "cloud_accounts",
};

const singular = (name) => (name.endsWith("ies") ? name.slice(0, -3) + "y" : name.replace(/s$/, ""));

const spec = JSON.parse(fs.readFileSync("public-open-api.json", "utf8"));
const ignore = JSON.parse(fs.readFileSync(path.join(__dirname, "api-coverage-ignore.json"), "utf8"));

const entries = new Map(Object.entries(HAND_WRITTEN));
const errors = [];
for (const [apiPath, operations] of Object.entries(spec.paths)) {
  const op = operations.get;
  if (!op) continue;
  const tags = op.tags || [];
  if (tags.every((tag) => ignore.tags[tag]) || ignore.endpoints[`GET ${apiPath}`]) continue;

  const m = apiPath.match(/^\/v\d+\/(.+?)(\/\{\w+\})?$/);
  if (!m || m[1].includes("{")) {
    errors.push(`GET ${apiPath} is neither a by-id read nor a list: model it or exclude it in tools/api-coverage-ignore.json`);
    continue;
  }
  const plural = NAME_OVERRIDES[m[1]] || m[1].replace(/[/-]/g, "_");
  const name = m[2] ? singular(plural) : plural;
  if (name in HAND_WRITTEN) continue;
  if (entries.has(name)) errors.push(`GET ${apiPath} and ${entries.get(name)} both derive the data source "${name}": add a name override`);
  entries.set(name, apiPath);
}
for (const endpoint of Object.keys(ignore.endpoints)) {
  const [method, apiPath] = endpoint.split(" ");
  if (!spec.paths[apiPath]?.[method.toLowerCase()]) errors.push(`excluded endpoint ${endpoint} is not in the spec`);
}
if (errors.length) {
  console.error(errors.join("\n"));
  process.exit(1);
}

const block = [...entries].map(([name, apiPath]) => `  ${name}:\n    read:\n      path: ${apiPath}\n      method: GET\n`).join("");
const config = fs.readFileSync("generator_config.yml", "utf8");
const blockPattern = /^(# Derived from[^\n]*\n)?data_sources:\n[\s\S]*?\n(?=resources:\n)/m;
if (!blockPattern.test(config)) {
  console.error("data_sources: block not found in generator_config.yml");
  process.exit(1);
}
fs.writeFileSync(
  "generator_config.yml",
  config.replace(blockPattern, () => `# Derived from the spec by tools/gen-data-source-config.js: do not edit, see tools/api-coverage-ignore.json.\ndata_sources:\n${block}\n`),
);
