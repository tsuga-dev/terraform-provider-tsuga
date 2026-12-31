import {test} from 'node:test';
import assert from 'node:assert/strict';
import {execFileSync} from 'node:child_process';
import {mkdtemp, mkdir, readFile, rm, writeFile} from 'node:fs/promises';
import {tmpdir} from 'node:os';
import path from 'node:path';
import {fileURLToPath} from 'node:url';

test('Terraform validates every exported resource against the built provider', {timeout:120000}, async () => {
  const root = fileURLToPath(new URL('../../', import.meta.url));
  let directory;
  try {
    directory = await mkdtemp(path.join(tmpdir(), 'terraform-export-validation-'));
    const platform = JSON.parse(execFileSync('go', ['env','-json','GOOS','GOARCH'], {encoding:'utf8'}));
    const mirror = path.join(directory, 'mirror');
    const providerPath = path.join(mirror, 'registry.terraform.io/tsuga-dev/tsuga/0.0.0', `${platform.GOOS}_${platform.GOARCH}`);
    await mkdir(providerPath, {recursive:true});
    execFileSync('go', ['build','-o',path.join(providerPath,'terraform-provider-tsuga_v0.0.0'),'.'], {cwd:root, stdio:'pipe'});
    // The package ships few resources, so validate the golden exports: they cover every resource, and the browser test matches the modules to them.
    const goldens = path.join(root,'internal/provider/testdata/terraform-export');
    const fixtures = JSON.parse(await readFile(path.join(goldens,'fixtures.json'),'utf8'));
    let configuration = 'terraform {\n required_providers {\n tsuga = { source = "tsuga-dev/tsuga", version = "0.0.0" }\n }\n}\n';
    for (const fixture of fixtures) {
      configuration += await readFile(path.join(goldens,`${fixture.name}.tf`),'utf8');
    }
    await writeFile(path.join(directory,'main.tf'), configuration);
    const cliConfig = path.join(directory,'terraform.rc');
    await writeFile(cliConfig, `provider_installation {\n dev_overrides { "registry.terraform.io/tsuga-dev/tsuga" = ${JSON.stringify(providerPath)} }\n}\n`);
    const options = {cwd:directory, encoding:'utf8', env:{...process.env, TF_CLI_CONFIG_FILE:cliConfig, CHECKPOINT_DISABLE:'1', TF_IN_AUTOMATION:'1'}};
    execFileSync('terraform',['validate','-no-color'], options);
  } catch(error) {
    throw new Error(`${error.message}\n${error.stdout ?? ''}\n${error.stderr ?? ''}`, {cause:error});
  } finally {
    if (directory) await rm(directory, {recursive:true,force:true});
  }
});
