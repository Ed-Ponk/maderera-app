import { spawnSync } from 'node:child_process';
import { mkdir, mkdtemp, readdir, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { compareCases, readCases } from './test-integrity.mjs';

const root = fileURLToPath(new URL('../', import.meta.url));
const reportRoot = path.join(root, 'dist/vitest-ci');
const relativePath = filename => path.relative(root, filename).split(path.sep).join('/');
const compareJest = process.argv[2] === '--compare-jest';

async function run() {
  if (process.argv.length !== (compareJest ? 3 : 2)) {
    throw new Error('Only --compare-jest is accepted. CI always runs the full suite.');
  }
  const expected = (await readdir(path.join(root, 'src'), { recursive: true }))
    .filter(filename => filename.endsWith('.spec.ts'))
    .map(filename => `src/${filename.split(path.sep).join('/')}`)
    .sort();
  if (!expected.length) throw new Error('No Angular test specs found.');

  await mkdir(reportRoot, { recursive: true });
  const runDir = await mkdtemp(path.join(reportRoot, 'run-'));
  console.log(`Test artifacts: ${runDir}`);
  await writeFile(path.join(runDir, 'expected.json'), JSON.stringify({ sources: expected }, null, 2));
  const filename = path.join(runDir, 'results.json');
  const startedAt = Date.now();
  runNode([
    'node_modules/@angular/cli/bin/ng.js', 'test', '--watch=false', '--reporters=json',
    `--output-file=${filename}`, '--coverage', '--coverage-reporters=json-summary',
  ], { VITEST_COVERAGE_DIR: path.join(runDir, 'coverage') });
  const vitest = await readCases(filename, { expected, suitePath: relativePath, startedAt });

  if (compareJest) {
    const jestDir = path.join(runDir, 'jest');
    const sourcesByBundle = new Map(expected.map(source => [path.basename(source, '.ts') + '.mjs', source]));
    const jestStartedAt = Date.now();
    runNode(['scripts/test-ci.mjs'], { JEST_CI_REPORT_DIR: jestDir });
    const jest = await readCases(path.join(jestDir, 'results.json'), {
      expected, suitePath: filename => sourcesByBundle.get(path.basename(filename)), startedAt: jestStartedAt,
    });
    compareCases(vitest, jest);
  }
  console.log(`${expected.length} spec files, ${vitest.length} passed tests${compareJest ? ' with matching Jest cases' : ''}.`);
}

function runNode(args, env = {}) {
  const result = spawnSync(process.execPath, args, {
    cwd: root, env: { ...process.env, ...env, CI: 'true' }, stdio: 'inherit',
  });
  if (result.error) throw result.error;
  if (result.status !== 0) {
    process.exitCode = result.status ?? 1;
    throw new Error(`Test process exited with ${result.status ?? result.signal}.`);
  }
}

try {
  await run();
} catch (error) {
  console.error(error.message);
  process.exitCode ||= 1;
}
