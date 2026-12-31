function assert(condition, message) {
  if (!condition) throw new Error(message);
}

export async function verifyExporter(createTerraformExporter, fixtures, readGolden) {
  const originalGo = globalThis.Go;
  const originalBridge = globalThis.tsugaTerraformExport;
  const [exporter, second] = await Promise.all([createTerraformExporter(), createTerraformExporter()]);
  try {
    for (const fixture of fixtures) {
      const options = {resourceName: fixture.name.replaceAll('-', '_'), includeImport: true};
      const result = await exporter.exportResource(fixture.resourceType, fixture.resource, options);
      const method = 'export'+fixture.resourceType.slice('tsuga_'.length).split('_').map(s => s[0].toUpperCase()+s.slice(1)).join('');
      assert(typeof exporter[method] === 'function', `Missing binding: ${method}`);
      assert((await exporter[method](fixture.resource, options)).hcl === result.hcl, `${method} disagrees with generic export`);
      assert(result.hcl === await readGolden(fixture.name), `${fixture.name} differs from native Go export`);
    }
    const route = {...fixtures.find(({resourceType}) => resourceType === 'tsuga_route').resource, name:'${literal} %{literal}\n"quotes" \\ 🌲'};
    const hcl = (await exporter.exportRoute(route)).hcl;
    assert(hcl.includes('$${literal}') && hcl.includes('%%{literal}'), 'Template escaping changed literal strings');
    assert(!hcl.includes('import {'), 'Imports must be opt-in');
    for (const invalid of [null, [], 4, '{}', '{', '{"name":12}']) {
      let rejected = false;
      try { await exporter.exportRoute(invalid); } catch { rejected = true; }
      assert(rejected, `Accepted invalid resource: ${invalid}`);
    }
    assert((await exporter.exportRoute(route)).hcl === hcl, 'Failed call corrupted the runtime');
    const closing = exporter.close();
    assert(exporter.close() === closing, 'Concurrent close resolved before shutdown');
    await closing;
    let closedRejected = false;
    try { await exporter.exportRoute(route); } catch { closedRejected = true; }
    assert(closedRejected, 'Closed runtime accepted work');
    assert((await second.exportRoute(route)).hcl === hcl, 'Closing one runtime broke another');
    assert(globalThis.Go === originalGo && globalThis.tsugaTerraformExport === originalBridge, 'Go runtime polluted host globals');
    return fixtures.length;
  } finally {
    await exporter.close();
    await second.close();
  }
}
