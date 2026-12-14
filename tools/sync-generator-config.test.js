const test = require("node:test");
const assert = require("node:assert");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const { sync } = require("./sync-generator-config.js");

const json = { 200: { content: { "application/json": {} } } };
const crud = (p, tag) => ({
  [p]: { post: { tags: [tag], responses: json } },
  [`${p}/{id}`]: {
    get: { tags: [tag] },
    put: { tags: [tag], responses: json },
    delete: { tags: [tag] },
  },
});

test("adds new resources once, skips covered and forbidden", () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "sync-"));
  const spec = path.join(dir, "spec.json");
  const cfg = path.join(dir, "cfg.yml");
  const log = path.join(dir, "CHANGELOG.md");
  fs.writeFileSync(
    spec,
    JSON.stringify({
      paths: {
        ...crud("/v1/monitors", "monitors"),
        ...crud("/v1/widget-boxes", "widgets"),
        ...crud("/v1/secrets", "billing"),
      },
    }),
  );
  fs.writeFileSync(
    cfg,
    "resources:\n  monitor:\n    create:\n      path: /v1/monitors\n      method: POST\n",
  );
  fs.writeFileSync(log, "# Changelog\n\n## [Unreleased]\n\n## [1.0.0] - 2026-01-01\n\n### Added\n\n- old\n");
  const before = fs.readFileSync(cfg, "utf8");

  assert.deepStrictEqual(sync(spec, cfg, log, ["billing"]), ["widget_box"]);
  const after = fs.readFileSync(cfg, "utf8");
  assert.ok(after.startsWith(before));
  assert.strictEqual(after.match(/^ {2}\w+:$/gm).length, 2);
  assert.match(after, /widget_box:[\s\S]*\/v1\/widget-boxes\/\{id\}/);
  const changelog = fs.readFileSync(log, "utf8");
  assert.match(changelog, /## \[Unreleased\]\n\n### Added\n\n- Added `tsuga_widget_box` resource\n\n## \[1\.0\.0\]/);

  assert.deepStrictEqual(sync(spec, cfg, log, ["billing"]), []);
  assert.strictEqual(fs.readFileSync(cfg, "utf8"), after);
  assert.strictEqual(fs.readFileSync(log, "utf8"), changelog);
});

const setup = (changelog) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "sync-"));
  const spec = path.join(dir, "spec.json");
  const cfg = path.join(dir, "cfg.yml");
  const log = path.join(dir, "CHANGELOG.md");
  fs.writeFileSync(spec, JSON.stringify({ paths: crud("/v1/widget-boxes", "widgets") }));
  fs.writeFileSync(cfg, "resources:\n");
  fs.writeFileSync(log, changelog);
  return { spec, cfg, log };
};

test("adds to Unreleased even if a released section has the bullet", () => {
  const { spec, cfg, log } = setup(
    "# Changelog\n\n## [Unreleased]\n\n## [1.0.0] - 2026-01-01\n\n### Added\n\n- Added `tsuga_widget_box` resource\n",
  );
  assert.deepStrictEqual(sync(spec, cfg, log, []), ["widget_box"]);
  assert.match(
    fs.readFileSync(log, "utf8"),
      /## \[Unreleased\]\n\n### Added\n\n- Added `tsuga_widget_box` resource\n\n## \[1\.0\.0\]/,
  );
});

test("skips endpoints whose requestBody is a $ref", () => {
  const { spec, cfg, log } = setup("# Changelog\n\n## [Unreleased]\n");
  const paths = crud("/v1/widget-boxes", "widgets");
  paths["/v1/widget-boxes"].post.requestBody = { $ref: "#/components/requestBodies/B" };
  fs.writeFileSync(spec, JSON.stringify({ paths }));
  assert.deepStrictEqual(sync(spec, cfg, log, []), []);
  assert.strictEqual(fs.readFileSync(cfg, "utf8"), "resources:\n");
});

test("skips endpoints whose writes respond without a JSON body", () => {
  const { spec, cfg, log } = setup("# Changelog\n\n## [Unreleased]\n");
  const paths = crud("/v1/widget-boxes", "widgets");
  paths["/v1/widget-boxes/{id}"].put.responses = { 204: {} };
  fs.writeFileSync(spec, JSON.stringify({ paths }));
  assert.deepStrictEqual(sync(spec, cfg, log, []), []);
  assert.strictEqual(fs.readFileSync(cfg, "utf8"), "resources:\n");
});

test("falls back to PATCH when PUT is unusable", () => {
  const { spec, cfg, log } = setup("# Changelog\n\n## [Unreleased]\n");
  const paths = crud("/v1/widget-boxes", "widgets");
  paths["/v1/widget-boxes/{id}"].put.responses = { 204: {} };
  paths["/v1/widget-boxes/{id}"].patch = { tags: ["widgets"], responses: json };
  fs.writeFileSync(spec, JSON.stringify({ paths }));
  assert.deepStrictEqual(sync(spec, cfg, log, []), ["widget_box"]);
  assert.match(fs.readFileSync(cfg, "utf8"), /update:\n {6}path: \/v1\/widget-boxes\/\{id\}\n {6}method: PATCH/);
});

test("throws without Unreleased section and leaves config unwritten", () => {
  const { spec, cfg, log } = setup("# Changelog\n\n## [1.0.0] - 2026-01-01\n");
  assert.throws(() => sync(spec, cfg, log, []), /no "## \[Unreleased\]" section/);
  assert.strictEqual(fs.readFileSync(cfg, "utf8"), "resources:\n");
});
