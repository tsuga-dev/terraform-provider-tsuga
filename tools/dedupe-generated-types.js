#!/usr/bin/env node

/**
 * tfplugingen-framework emits one Go type pair (XType and XValue) per nested attribute, so a shape
 * the dashboard repeats in every visualization (queries, events overlay, y axis...) is generated
 * dozens of times. This keeps one of each family of types that differ by name only, and points
 * every reference at it. Two families are the same when their code is, once their own name and the
 * names of the families they refer to are replaced by what those are: a family therefore merges
 * with another only if everything below it does.
 *
 * Usage: dedupe-generated-types.js <generated.go>   (rewrites the file; run gofmt afterwards)
 */
const fs = require("fs");

const file = process.argv[2];
if (!file) {
  console.error("Usage: dedupe-generated-types.js <generated.go>");
  process.exit(1);
}
const source = fs.readFileSync(file, "utf8");

const MARKER = /^var _ basetypes\.ObjectTypable = (\w+)Type\{\}$/gm;
const markers = [...source.matchAll(MARKER)];
if (!markers.length) process.exit(0);

// The families are contiguous: from one marker to the next, the last one up to the end of the file.
const families = markers.map((m, i) => ({
  name: m[1],
  start: m.index,
  end: i + 1 < markers.length ? markers[i + 1].index : source.length,
}));
const head = source.slice(0, families[0].start);
for (const family of families) family.text = source.slice(family.start, family.end);

const names = families.map((f) => f.name).sort((a, b) => b.length - a.length);
// A type of another generated package (`resource_team.TagsType`) is not one of this file's, whatever its name.
const reference = new RegExp(`(?<!\\b(?:resource|datasource)_\\w+\\.)\\b(New)?(${names.join("|")})(Type|Value)(Null|Unknown|Must)?\\b`, "g");

const canonical = new Map();
const signatures = new Map();
const byName = new Map(families.map((f) => [f.name, f]));
function canonicalOf(name, stack = []) {
  if (canonical.has(name)) return canonical.get(name);
  if (stack.includes(name)) throw new Error(`type cycle through ${name}`);
  // Struct alignment depends on the length of the names: compare without it.
  const signature = byName.get(name).text.replace(reference, (_, news = "", ref, kind, suffix = "") => {
    const id = ref === name ? "@self" : "@" + canonicalOf(ref, [...stack, name]);
    return `${news}${id}${kind}${suffix}`;
  }).replace(/[ \t]+/g, " ");
  if (!signatures.has(signature)) signatures.set(signature, name);
  canonical.set(name, signatures.get(signature));
  return canonical.get(name);
}
for (const family of families) canonicalOf(family.name);

const kept = families.filter((f) => canonical.get(f.name) === f.name);
const rewrite = (text) => text.replace(reference, (_, news = "", ref, kind, suffix = "") => `${news}${canonical.get(ref)}${kind}${suffix}`);
fs.writeFileSync(file, rewrite(head + kept.map((f) => f.text).join("")));
console.error(`dedupe-generated-types: ${families.length} -> ${kept.length} type families`);
