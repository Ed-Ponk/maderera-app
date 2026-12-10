import assert from 'node:assert/strict';
import { mkdtemp, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { compareCases, readCases } from './test-integrity.mjs';

const expected = ['src/one.spec.ts', 'src/two.spec.ts'];
const startedAt = 1000;
const options = { expected, suitePath: name => name, startedAt };
const complete = {
  success: true, startTime: startedAt, numTotalTests: 2, numPassedTests: 2,
  testResults: expected.map(name => ({
    name, status: 'passed',
    assertionResults: [{ title: 'runs', status: 'passed', ancestorTitles: ['suite'] }],
  })),
};

async function verify(t, contents) {
  const dir = await mkdtemp(path.join(tmpdir(), 'test-integrity-'));
  t.after(() => rm(dir, { recursive: true, force: true }));
  const filename = path.join(dir, 'results.json');
  if (contents !== undefined) await writeFile(filename, contents);
  return readCases(filename, options);
}

test('accepts a complete report and compares individual cases', async t => {
  const cases = await verify(t, JSON.stringify(complete));
  assert.equal(cases.length, 2);
  compareCases(cases, [...cases]);
  assert.throws(() => compareCases(cases, [cases[0], cases[1].replace('runs', 'changed')]), /same cases/);
});
test('rejects a missing, malformed or stale report', async t => {
  await assert.rejects(() => verify(t, undefined), { code: 'ENOENT' });
  await assert.rejects(() => verify(t, '{'), SyntaxError);
  await assert.rejects(() => verify(t, JSON.stringify({ ...complete, startTime: startedAt - 1 })), /previous run/);
});
test('rejects zero tests and missing, duplicate or unexpected suites', async t => {
  await assert.rejects(() => verify(t, JSON.stringify({ ...complete, numTotalTests: 0 })), /At least one/);
  const [first, second] = complete.testResults;
  for (const testResults of [[], [first], [first, first], [first, { ...second, name: 'wrong.spec.ts' }]]) {
    await assert.rejects(() => verify(t, JSON.stringify({ ...complete, testResults })), /discovered specs/);
  }
});
test('rejects failed and omitted cases', async t => {
  await assert.rejects(() => verify(t, JSON.stringify({ ...complete, success: false })), /report success/);
  const [first, second] = complete.testResults;
  for (const status of ['failed', 'skipped', 'pending', 'todo']) {
    const testResults = [{ ...first, assertionResults: [{ ...first.assertionResults[0], status }] }, second];
    await assert.rejects(() => verify(t, JSON.stringify({ ...complete, testResults })), /Test did not pass/);
  }
});
test('rejects an incomplete case list and empty suites', async t => {
  await assert.rejects(() => verify(t, JSON.stringify({ ...complete, numTotalTests: 3, numPassedTests: 3 })), /Case count/);
  const [first, second] = complete.testResults;
  await assert.rejects(() => verify(t, JSON.stringify({
    ...complete, testResults: [{ ...first, assertionResults: [] }, second],
  })), /No tests in suite/);
});
