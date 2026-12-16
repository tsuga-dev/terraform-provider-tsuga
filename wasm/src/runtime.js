import {createGoRuntime} from './go-runtime.js';
import {bindResources, resourceTypes} from './resources.js';

async function instantiateResource(source) {
  if (typeof Response !== 'undefined' && source instanceof Response) {
    if (!source.ok) throw new Error(`Unable to load Terraform exporter: HTTP ${source.status}`);
    source = await source.arrayBuffer();
  }
  const {go, bridge, dispose} = createGoRuntime();
  const instantiated = await WebAssembly.instantiate(source, go.importObject);
  const instance = instantiated instanceof WebAssembly.Instance ? instantiated : instantiated.instance;
  let failure;
  let closed = false;
  const completed = go.run(instance).then(
    () => { dispose(); if (!closed) failure = new Error('Terraform export runtime exited unexpectedly'); },
    (error) => { dispose(); failure = error; },
  );
  const api = bridge.tsugaTerraformExport;
  if (!api) {
    await completed;
    throw failure ?? new Error('Terraform export runtime did not initialize');
  }
  return {
    exportJSON(request) {
      if (failure) throw failure;
      return api.exportJSON(request);
    },
    async close() {
      if (!closed) {
        closed = true;
        if (!go.exited) api.close();
      }
      await completed;
    },
  };
}

export function instantiateExporter(source) {
  const perType = typeof source === 'function';
  const runtimes = new Map();
  let closed = false;
  let shutdown;
  function runtimeFor(resourceType) {
    const key = perType ? resourceType : '';
    let runtime = runtimes.get(key);
    if (!runtime) {
      runtime = Promise.resolve(perType ? source(resourceType) : source).then(instantiateResource);
      runtime.catch(() => runtimes.delete(key));
      runtimes.set(key, runtime);
    }
    return runtime;
  }
  async function exportResource(resourceType, resource, options = {}) {
    if (closed) throw new Error('Terraform exporter is closed');
    if (!resourceTypes.includes(resourceType)) throw new Error(`Unsupported Terraform resource: ${resourceType}`);
    const resourceJSON = typeof resource === 'string' ? resource : JSON.stringify(resource);
    const parsed = typeof resource === 'string' ? JSON.parse(resource) : resource;
    if (parsed === null || typeof parsed !== 'object' || Array.isArray(parsed)) {
      throw new TypeError('Resource must be a JSON object');
    }
    const request = JSON.stringify({
      resourceType,
      resourceName: options.resourceName,
      includeImport: options.includeImport,
    });
    const runtime = await runtimeFor(resourceType);
    if (closed) throw new Error('Terraform exporter is closed');
    const response = JSON.parse(runtime.exportJSON(`${request.slice(0, -1)},"resource":${resourceJSON}}`));
    if (!response.ok) throw new Error(response.error);
    return response.result;
  }
  return {
    exportResource,
    ...bindResources(exportResource),
    close() {
      closed = true;
      return (shutdown ??= (async () => {
        const pending = [...runtimes.values()];
        runtimes.clear();
        for (const result of await Promise.allSettled(pending)) {
          if (result.status === 'fulfilled') await result.value.close();
        }
      })());
    },
  };
}
