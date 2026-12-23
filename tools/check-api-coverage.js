#!/usr/bin/env node

/**
 * Fails when a tag of public-open-api.json has no operation in generator_config.yml (a resource
 * or data source path), is not listed with a reason in the `tags` of tools/api-coverage-ignore.json,
 * and does not have all its GET endpoints listed in the `endpoints` of that file.
 * Also fails on an ignored tag that is covered or no longer in the spec, or without a reason.
 */
const fs = require("fs");
const path = require("path");

const spec = JSON.parse(fs.readFileSync("public-open-api.json", "utf8"));
const ignored = JSON.parse(fs.readFileSync(path.join(__dirname, "api-coverage-ignore.json"), "utf8"));

const configured = new Set();
for (const line of fs.readFileSync("generator_config.yml", "utf8").split("\n")) {
  const m = line.match(/^      path: (.+)$/);
  if (m) configured.add(m[1]);
}

const covered = new Set();
const tags = new Set();
const unexcludedReads = new Set();
const reads = new Set();
for (const [apiPath, operations] of Object.entries(spec.paths)) {
  for (const [method, operation] of Object.entries(operations)) {
    for (const tag of operation.tags || []) {
      tags.add(tag);
      if (configured.has(apiPath)) covered.add(tag);
      if (method === "get") {
        reads.add(tag);
        if (!ignored.endpoints[`GET ${apiPath}`]) unexcludedReads.add(tag);
      }
    }
  }
}

const errors = [];
for (const tag of [...tags].sort()) {
  const readsAllExcluded = reads.has(tag) && !unexcludedReads.has(tag);
  if (!covered.has(tag) && !ignored.tags[tag] && !readsAllExcluded) {
    errors.push(`tag "${tag}" is not in generator_config.yml and not ignored in tools/api-coverage-ignore.json`);
  }
}
for (const [tag, reason] of Object.entries(ignored.tags)) {
  if (!tags.has(tag)) errors.push(`ignored tag "${tag}" is not in the spec`);
  else if (covered.has(tag)) errors.push(`ignored tag "${tag}" is covered by generator_config.yml`);
  if (!reason) errors.push(`ignored tag "${tag}" has no reason`);
}
for (const [endpoint, reason] of Object.entries(ignored.endpoints)) {
  if (!reason) errors.push(`excluded endpoint ${endpoint} has no reason`);
  if (configured.has(endpoint.split(" ")[1])) errors.push(`excluded endpoint ${endpoint} is in generator_config.yml`);
}

if (errors.length) {
  console.error(errors.join("\n"));
  process.exit(1);
}
console.log(`${covered.size} tags covered, ${Object.keys(ignored.tags).length} ignored, ${Object.keys(ignored.endpoints).length} endpoints excluded`);
