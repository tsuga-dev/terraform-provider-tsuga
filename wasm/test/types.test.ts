import {createTerraformExporter, type ExportResult, type ResourceType} from '../dist/index.js';

async function checkBindings() {
  const exporter = await createTerraformExporter();
  const resource = {id:'example', name:'Example', visibility:'public'};
  const result: ExportResult = await exporter.exportRoute(resource, {includeImport:true});
  const type: ResourceType = 'tsuga_dashboard';
  await exporter.exportResource(type, resource);
  await exporter.exportMonitor('{"id":"monitor"}');
  // @ts-expect-error An unknown provider resource must not typecheck.
  exporter.exportResource('tsuga_does_not_exist', resource);
  // @ts-expect-error A provider resource the package does not ship must not typecheck.
  exporter.exportResource('tsuga_team', resource);
  // @ts-expect-error Options must be typed.
  exporter.exportRoute(resource, {includeImport:'yes'});
  await exporter.close();
  return result;
}

void checkBindings;
