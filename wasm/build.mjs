import {execFile, execFileSync} from 'node:child_process';
import {copyFile, mkdir, mkdtemp, readFile, rm, writeFile} from 'node:fs/promises';
import os from 'node:os';
import {promisify} from 'node:util';
import {fileURLToPath} from 'node:url';
import path from 'node:path';

const run = promisify(execFile);
const directory = fileURLToPath(new URL('.', import.meta.url));
const root = path.dirname(directory);
const dist = path.join(directory, 'dist');
const generated = path.join(directory, 'generated');
await rm(dist, {recursive: true, force: true});
await mkdir(path.join(dist, 'wasm'), {recursive: true});
const scratch = await mkdtemp(path.join(os.tmpdir(), 'terraform-export-'));
const manifest = path.join(scratch, 'factories.json');
execFileSync('go', ['run', './cmd/terraform-export-bindings', generated, manifest], {cwd: root, stdio: 'inherit'});
for (const name of ['resources.js', 'index.d.ts']) await copyFile(path.join(generated, name), path.join(dist, name));
// A per-type overlay of factory.go exports through a single factory, so the linker only keeps that one resource.
const factories = Object.entries(JSON.parse(await readFile(manifest, 'utf8')));
const wasmDirectory = path.join(root, 'cmd', 'terraform-export-wasm');
const jobs = [[null, null], ...factories];
const env = {...process.env, GOOS: 'js', GOARCH: 'wasm', CGO_ENABLED: '0'};
let next = 0;
async function worker() {
  while (next < jobs.length) {
    const [type, constructor] = jobs[next++];
    if (type === null) {
      await run('go', ['build', '-trimpath', '-ldflags=-s -w', '-o', path.join(dist, 'terraform-export.wasm'), './cmd/terraform-export-wasm'], {cwd: root, env});
      continue;
    }
    const source = path.join(scratch, `${type}.go`);
    const overlay = path.join(scratch, `${type}.json`);
    await writeFile(source, `//go:build js && wasm\n\npackage main\n\nimport (\n\t"context"\n\t"terraform-provider-tsuga/internal/provider"\n)\n\nfunc exportTerraform(ctx context.Context, req provider.TerraformExportRequest) (provider.TerraformExportResult, error) {\n\treturn provider.ExportTerraformResource(ctx, provider.${constructor}, req)\n}\n`);
    await writeFile(overlay, JSON.stringify({Replace: {[path.join(wasmDirectory, 'factory.go')]: source}}));
    await run('go', ['build', '-trimpath', '-ldflags=-s -w', '-overlay', overlay, '-o', path.join(dist, 'wasm', `${type}.wasm`), './cmd/terraform-export-wasm'], {
      cwd: root,
      env,
    });
  }
}
await Promise.all(Array.from({length: Math.min(os.availableParallelism(), jobs.length)}, worker));
await rm(scratch, {recursive: true, force: true});
const goRoot = execFileSync('go', ['env', 'GOROOT'], {encoding: 'utf8'}).trim();
const runtime = await readFile(path.join(goRoot, 'lib', 'wasm', 'wasm_exec.js'), 'utf8');
// Give each instance its own Go global and callback registry. This also avoids
// overwriting another package's Go runtime when multiple Go versions coexist.
await writeFile(path.join(dist, 'go-runtime.js'), `const hostGlobal = globalThis;
export function createGoRuntime() {
  const timers = new Set();
  const setTimeout = (callback, delay) => {
    const id = hostGlobal.setTimeout(() => { timers.delete(id); callback(); }, delay);
    timers.add(id);
    return id;
  };
  const clearTimeout = (id) => { timers.delete(id); hostGlobal.clearTimeout(id); };
  const globalThis = new Proxy(Object.create(null), {
    get(target, key) {
      return Object.hasOwn(target, key) ? target[key] : Reflect.get(hostGlobal, key, hostGlobal);
    },
  });
${runtime}
  return {
    go: new globalThis.Go(),
    bridge: globalThis,
    dispose: () => { for (const id of timers) hostGlobal.clearTimeout(id); timers.clear(); },
  };
}
`);
try {
  await copyFile(path.join(goRoot, 'LICENSE'), path.join(dist, 'GO-LICENSE'));
} catch (error) {
  if (error.code !== 'ENOENT') throw error;
  // Homebrew installs the license next to libexec rather than inside GOROOT.
  await copyFile(path.join(goRoot, '..', 'LICENSE'), path.join(dist, 'GO-LICENSE'));
}
await copyFile(path.join(root, 'LICENSE'), path.join(directory, 'LICENSE'));
for (const name of ['runtime.js', 'browser.js']) {
  await copyFile(path.join(directory, 'src', name), path.join(dist, name));
}
const version = execFileSync('go', ['version'], {encoding: 'utf8'}).trim();
await writeFile(path.join(dist, 'build.json'), JSON.stringify({go: version}, null, 2)+'\n');
console.log(`Built ${dist}`);
