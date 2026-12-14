#!/usr/bin/env node
// Adds CRUD resources found in the OpenAPI spec but missing from generator_config.yml (and the
// CHANGELOG). Usage: node sync-generator-config.js [spec] [generator_config.yml] [CHANGELOG.md]
const fs = require("node:fs");
const path = require("node:path");

// Not provider resources despite looking like CRUD; listed by path.
const IGNORED_PATHS = [];

const forbiddenTags = () => {
  const sh = fs.readFileSync(path.join(__dirname, "../../codegen/generate.sh"), "utf8");
  return (sh.match(/^FORBIDDEN_TAGS=\(([^)]*)\)/m)?.[1] ?? "").split(/\s+/).filter(Boolean);
};

const singular = (s) =>
      s.endsWith("ies") ? s.slice(0, -3) + "y" : s.replace(/(?<=(?:x|ch|sh|ss))es$|s$/, "");
const snake = (s) => s.replace(/-/g, "_");

function sync(specPath, configPath, changelogPath, forbidden = forbiddenTags()) {
  const spec = JSON.parse(fs.readFileSync(specPath, "utf8"));
  let config = fs.readFileSync(configPath, "utf8");
  const resourcesBlock = config.slice(config.search(/^resources:/m));
  const coveredPaths = new Set([...resourcesBlock.matchAll(/path: (\S+)/g)].map((m) => m[1]));
  const names = new Set([...resourcesBlock.matchAll(/^ {2}(\w+):$/gm)].map((m) => m[1]));

  const allowed = (op) => op && !(op.tags ?? []).some((t) => forbidden.includes(t));
  // mirrors gen-resources fields(): at least one 2xx, each with a JSON body
  const jsonWrite = (op) => {
    const ok = Object.entries(op.responses ?? {}).filter(([c]) => c.startsWith("2"));
    return ok.length > 0 && ok.every(([, r]) => r.content?.["application/json"]);
  };
  const writable = (op) => allowed(op) && !op.requestBody?.$ref && jsonWrite(op);
  const added = [];
  let append = "";

  for (const [p, ops] of Object.entries(spec.paths)) {
    const item = `${p}/{id}`;
    const one = spec.paths[item];
    const update = one && ["put", "patch"].find((m) => writable(one[m]));
    if (
      p.includes("{") ||
        IGNORED_PATHS.includes(p) ||
        coveredPaths.has(p) ||
        coveredPaths.has(item) ||
        !writable(ops.post) ||
        !allowed(one?.get) ||
        !update ||
        !allowed(one.delete)
    ) {
      continue;
    }
    const segs = p.split("/").filter((s) => s && !/^v\d+$/.test(s));
    let i = segs.length - 1;
    let name = snake(singular(segs[i]));
    while (names.has(name) && i > 0) name = `${snake(segs[--i])}_${name}`;
    if (names.has(name)) continue;
    names.add(name);
    added.push(name);
    append += `  ${name}:\n`;
    for (const [op, pp, method] of [
      ["create", p, "POST"],
      ["read", item, "GET"],
      ["update", item, update.toUpperCase()],
      ["delete", item, "DELETE"],
    ]) {
      append += `    ${op}:\n      path: ${pp}\n      method: ${method}\n`;
    }
  }

  if (!added.length) return added;
  let log = fs.readFileSync(changelogPath, "utf8");
  const m = /^## \[Unreleased\][^\n]*\n([\s\S]*?)(?=^## \[|(?![\s\S]))/m.exec(log);
  if (!m) throw new Error(`${changelogPath}: no "## [Unreleased]" section`);
  const lines = added
        .map((n) => `- Added \`tsuga_${n}\` resource`)
        .filter((l) => !m[1].includes(l));
  if (lines.length) {
    const start = m.index + m[0].length - m[1].length;
    const section = m[1];
    const hasAdded = /^### Added[^\n]*$/m.test(section);
    let newSection;
    if (hasAdded) {
      newSection = section.replace(/^### Added[^\n]*\n(?:\n)?((?:- .*\n)*)/m, (all, items) =>
        all.slice(0, all.length - items.length) + items + lines.join("\n") + "\n",
      );
    } else {
      newSection = `\n### Added\n\n${lines.join("\n")}\n` + (section.trim() ? section : "\n");
    }
    log = log.slice(0, start) + newSection + log.slice(start + section.length);
    fs.writeFileSync(changelogPath, log);
  }
  fs.writeFileSync(configPath, config.replace(/\n*$/, "\n") + append);
  return added;
}

module.exports = { sync };

if (require.main === module) {
  const [spec = "./public-open-api.json", cfg = "./generator_config.yml", log = "./CHANGELOG.md"] =
        process.argv.slice(2);
  for (const n of sync(spec, cfg, log)) console.log(n);
}
