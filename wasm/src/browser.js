import {instantiateExporter} from './runtime.js';
export {resourceTypes} from './resources.js';

const fetchWasm = (resourceType) => fetch(new URL(`./wasm/${resourceType}.wasm`, import.meta.url));

export async function createTerraformExporter(source = fetchWasm) {
  return instantiateExporter(source);
}
