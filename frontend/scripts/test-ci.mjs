import { spawnSync } from 'node:child_process';
import { mkdir, mkdtemp, readFile, readdir, writeFile, copyFile } from 'node:fs/promises';
import { createRequire } from 'node:module';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = fileURLToPath(new URL('../', import.meta.url));
const require = createRequire(import.meta.url);
const angularJest = path.join(
  path.dirname(require.resolve('@angular-devkit/build-angular/package.json')),
  'src/builders/jest',
);
const { buildApplicationInternal, ResultKind } = require('@angular/build/private');

async function run() {
  const reportRoot = path.join(root, 'dist', 'jest-ci');
  await mkdir(reportRoot, { recursive: true });
  const requestedDir = process.env.JEST_CI_REPORT_DIR;
  const runDir = requestedDir ? path.resolve(requestedDir) : await mkdtemp(path.join(reportRoot, 'run-'));
  if (requestedDir) {
    await mkdir(runDir);
  }
  const report = path.join(runDir, 'results.json');
  const manifest = path.join(runDir, 'expected.json');
  console.log(`Jest artifacts: ${runDir}`);

  const workspace = JSON.parse(await readFile(path.join(root, 'angular.json'), 'utf8'));
  const [[project, metadata]] = Object.entries(workspace.projects);
  const testOptions = metadata.architect.test.options;
  const sources = (await readdir(path.join(root, metadata.sourceRoot), { recursive: true }))
    .filter((name) => name.endsWith('.spec.ts'))
    .sort()
    .map((name) => path.join(metadata.sourceRoot, name));
  if (sources.length === 0) {
    throw new Error('No Angular test suites found.');
  }

  // Angular emits entry points at the root of the bundle directory.
  const expected = sources.map((name) => path.join(runDir, path.basename(name, '.ts') + '.mjs'));
  if (new Set(expected).size !== expected.length) {
    throw new Error('Angular test suite filenames must be unique.');
  }
  await writeFile(manifest, JSON.stringify({ sources, suites: expected }, null, 2));
  const bundles = buildApplicationInternal({
    entryPoints: new Set([
      ...sources.map((source) => `./${source}`),
      path.join(angularJest, 'jest-global.mjs'),
      path.join(root, 'scripts/jest-reference-globals.mjs'),
      path.join(angularJest, 'init-test-bed.mjs'),
    ]),
    tsConfig: testOptions.tsConfig,
    polyfills: ['zone.js', 'zone.js/testing'],
    outputPath: runDir,
    aot: false,
    index: false,
    outputHashing: 'none',
    outExtension: 'mjs',
    optimization: false,
    sourceMap: { scripts: true, styles: false, vendor: false },
    progress: false,
  }, {
    workspaceRoot: root,
    target: { project, target: 'test' },
    getProjectMetadata: async () => ({ ...metadata, cli: workspace.cli }),
    getWorkspaceMetadata: async () => workspace,
    logger: console,
    signal: new AbortController().signal,
  });

  for await (const result of bundles) {
    if (result.kind !== ResultKind.Full) {
      throw new Error('Angular did not produce a complete test build.');
    }
    for (const [name, file] of Object.entries(result.files)) {
      const destination = path.join(runDir, name);
      await mkdir(path.dirname(destination), { recursive: true });
      if (file.origin === 'memory') {
        await writeFile(destination, file.contents);
      } else {
        await copyFile(file.inputPath, destination);
      }
    }
  }

  const child = spawnSync(process.execPath, [
    '--experimental-vm-modules', require.resolve('jest/bin/jest'),
    '--config', path.join(angularJest, 'jest.config.mjs'),
    '--ci', '--runInBand', '--no-cache', '--rootDir', runDir,
    '--testEnvironment', 'jsdom', '--testMatch', '<rootDir>/**/*.spec.mjs',
    '--setupFilesAfterEnv', '<rootDir>/jest-global.mjs', '<rootDir>/jest-reference-globals.mjs', '<rootDir>/polyfills.mjs', '<rootDir>/init-test-bed.mjs',
    '--json', '--outputFile', report,
  ], { cwd: root, stdio: 'inherit' });
  if (child.error) throw child.error;
  if (child.status !== 0) {
    process.exitCode = child.status ?? 1;
    throw new Error(`Jest exited with ${child.status ?? child.signal}.`);
  }

  validateReport(JSON.parse(await readFile(report, 'utf8')), expected);
}

export function validateReport(report, expected) {
  if (expected.length === 0 || !report.success || !Array.isArray(report.testResults) ||
      !Number.isInteger(report.numTotalTests) || report.numTotalTests <= 0 ||
      report.numPassedTests !== report.numTotalTests ||
      report.numTotalTestSuites !== expected.length ||
      report.numPassedTestSuites !== expected.length) {
    throw new Error('Jest did not report a complete successful run with every test executed.');
  }
  const actual = new Set(report.testResults.map((suite) => suite.name));
  if (report.testResults.length !== expected.length || actual.size !== expected.length ||
      expected.some((suite) => !actual.has(suite)) ||
      report.testResults.some((suite) => suite.status !== 'passed' ||
        !suite.assertionResults?.length || suite.assertionResults.some((test) => test.status !== 'passed'))) {
    throw new Error('Unexpected, missing or incomplete Jest suites.');
  }
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  try {
    await run();
  } catch (error) {
    console.error(error.message);
    process.exitCode ||= 1;
  }
}
