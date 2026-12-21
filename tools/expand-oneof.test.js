const test = require("node:test");
const assert = require("node:assert");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const { execFileSync } = require("node:child_process");

const run = (script, file) =>
  execFileSync("node", [path.join(__dirname, script), file], { encoding: "utf8", maxBuffer: 1 << 30 });

test("a union of same-type enums becomes one enum", () => {
  const spec = JSON.parse(fs.readFileSync(path.join(__dirname, "../public-open-api.json"), "utf8"));
  spec.components.schemas.DataNormalizerData.properties.base = {
    anyOf: [
      { type: "number", enum: [1000] },
      { type: "number", enum: [1024] },
    ],
    description: "Display base for byte units.",
  };
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "expand-oneof-"));
  const file = path.join(dir, "spec.json");
  fs.writeFileSync(file, JSON.stringify(spec));
  fs.writeFileSync(file, run("flatten-data.js", file));
  const out = JSON.parse(run("expand-oneof.js", file));

  const body = (p) => out.paths[p].post.requestBody.content["application/json"].schema;
  const slo = body("/v1/slos").properties.configuration.properties.time.properties.normalizer;
  const expected = { description: "Display base for byte units.", type: "number", enum: [1000, 1024] };
  assert.deepStrictEqual(slo.properties.data.properties.base, expected);
  assert.match(JSON.stringify(body("/v1/dashboards")), /"base":\{"description":"Display base for byte units.","type":"number","enum":\[1000,1024\]\}/);
  assert.doesNotMatch(JSON.stringify(out.paths), /"anyOf":\[\{"type":"number","enum"/);
});
